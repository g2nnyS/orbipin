"""Shared iOS archive checks and manual GitHub Actions releases."""

import base64
import contextlib
import http.client
import json
import os
from pathlib import Path
import plistlib
import re
import secrets
import shlex
import subprocess
import sys
import tempfile
from urllib.parse import urlencode

APPLE = Path(__file__).resolve().parent.parent
APP = "com.orbipin.app"
WIDGET = APP + ".widgets"


def require(value, message):
    if not value:
        raise SystemExit(message)
    return value


def setting(name):
    # Remove secrets from the inherited environment of build subprocesses.
    return require(os.environ.pop(name, ""), f"Missing environment secret {name}")


def decode(name):
    try:
        return base64.b64decode("".join(setting(name).split()), validate=True)
    except ValueError:
        raise SystemExit(f"Invalid Base64 for {name}") from None


def validate(version, build):
    require(re.fullmatch(r"[0-9]+(?:\.[0-9]+){1,2}", version), "Invalid version")
    require(re.fullmatch(r"[1-9][0-9]{0,3}(?:\.[0-9]{1,2}){0,2}", build), "Invalid build number")


def run(*args):
    # Commands include passwords, provisioning details and a JWT. Never echo
    # their arguments or console output, even in the exception path.
    result = subprocess.run(args, cwd=APPLE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    require(result.returncode == 0, f"{args[0]} failed during {args[1]} (exit {result.returncode})")
    return result.stdout


@contextlib.contextmanager
def signing_identity(directory, certificate, password):
    p12 = directory / "distribution.p12"
    p12.write_bytes(certificate)
    keychain = directory / "signing.keychain-db"
    key = secrets.token_hex(32)
    previous = shlex.split(run("security", "list-keychains", "-d", "user").decode())
    run("security", "create-keychain", "-p", key, keychain)
    try:
        run("security", "set-keychain-settings", "-lut", "2700", keychain)
        run("security", "unlock-keychain", "-p", key, keychain)
        run("security", "import", p12, "-k", keychain, "-P", password, "-T", "/usr/bin/codesign")
        run("security", "set-key-partition-list", "-S", "apple-tool:,apple:,codesign:", "-s", "-k", key, keychain)
        run("security", "list-keychains", "-d", "user", "-s", keychain, *previous)
        yield
    finally:
        try:
            run("security", "list-keychains", "-d", "user", "-s", *previous)
        finally:
            run("security", "delete-keychain", keychain)


@contextlib.contextmanager
def profile(directory, raw, bundle):
    path = directory / (bundle + ".mobileprovision")
    path.write_bytes(raw)
    info = plistlib.loads(run("security", "cms", "-D", "-i", path))
    team, uuid, rights = info["TeamIdentifier"][0], info["UUID"], info["Entitlements"]
    require(re.fullmatch("[A-Z0-9]{10}", team) and re.fullmatch("[A-Fa-f0-9-]{36}", uuid),
            "Invalid profile metadata")
    require(rights["application-identifier"].endswith("." + bundle) and
            not info.get("ProvisionedDevices") and not info.get("ProvisionsAllDevices") and
            not rights.get("get-task-allow") and rights.get("aps-environment") == "production" and
            "group.com.orbipin.app" in rights.get("com.apple.security.application-groups", []),
            f"Expected an App Store profile for {bundle} with App Groups and Push Notifications")
    if bundle == APP:
        require("Default" in rights.get("com.apple.developer.applesignin", []),
                "Enable Sign in with Apple on the app profile")
    profiles = Path.home() / "Library/Developer/Xcode/UserData/Provisioning Profiles"
    profiles.mkdir(parents=True, exist_ok=True)
    installed = profiles / (uuid + ".mobileprovision")
    with installed.open("xb") as output:
        output.write(raw)
    try:
        yield team, uuid
    finally:
        installed.unlink(missing_ok=True)


def check_archive(archive, version, build):
    app = archive / "Products/Applications/OrbiPin.app"
    for bundle, path in [(APP, app), (WIDGET, app / "PlugIns/OrbiPinWidgets.appex")]:
        info = plistlib.loads((path / "Info.plist").read_bytes())
        require(info["CFBundleIdentifier"] == bundle and info["CFBundleShortVersionString"] == version
                and info["CFBundleVersion"] == build, f"Unexpected version or bundle ID for {bundle}")


def archive_args(archive, directory, team, version, build):
    return ("xcodebuild", "archive", "-project", "OrbiPin.xcodeproj", "-scheme", "OrbiPin",
            "-configuration", "Release", "-destination", "generic/platform=iOS", "-archivePath", archive,
            "-derivedDataPath", directory / "DerivedData", f"MARKETING_VERSION={version}",
            f"CURRENT_PROJECT_VERSION={build}", f"DEVELOPMENT_TEAM={team}")


def export_args(archive, directory, team, *, internal_only=True, profiles=None):
    options = directory / "ExportOptions.plist"
    settings = {
        "method": "app-store-connect", "destination": "upload", "teamID": team,
        "manageAppVersionAndBuildNumber": False, "uploadSymbols": True,
        "testFlightInternalTestingOnly": internal_only, "signingStyle": "automatic",
    }
    if profiles is not None:
        settings.update(signingStyle="manual", signingCertificate="Apple Distribution",
                        provisioningProfiles=profiles)
    options.write_bytes(plistlib.dumps(settings))
    return ("xcodebuild", "-exportArchive", "-archivePath", archive, "-exportOptionsPlist", options,
            "-exportPath", directory / "export")


def upload(directory, version, build, api_key, issuer, p8, *, internal_only):
    certificate, password = decode("IOS_DISTRIBUTION_P12_BASE64"), setting("IOS_DISTRIBUTION_PASSWORD")
    app, extension = decode("IOS_APP_PROFILE_BASE64"), decode("IOS_WIDGETS_PROFILE_BASE64")
    archive = directory / "OrbiPin.xcarchive"
    print("Checking signing assets", flush=True)
    with contextlib.ExitStack() as stack:
        team, app_id = stack.enter_context(profile(directory, app, APP))
        widget_team, widget_id = stack.enter_context(profile(directory, extension, WIDGET))
        require(team == widget_team, "App and widget must belong to the same team")
        stack.enter_context(signing_identity(directory, certificate, password))
        print("Archiving OrbiPin and its WidgetKit extension", flush=True)
        run(*archive_args(archive, directory, team, version, build),
            "CODE_SIGN_STYLE=Manual", "CODE_SIGN_IDENTITY=Apple Distribution",
            f"ORBIPIN_APP_PROFILE={app_id}", f"ORBIPIN_WIDGET_PROFILE={widget_id}")
        check_archive(archive, version, build)
        print("Uploading archive to App Store Connect", flush=True)
        run(*export_args(archive, directory, team, internal_only=internal_only,
                         profiles={APP: app_id, WIDGET: widget_id}),
            "-authenticationKeyPath", p8, "-authenticationKeyIssuerID", issuer, "-authenticationKeyID", api_key)
    print("Upload complete. Check processing and tester groups in App Store Connect.")


def apple_api(api_key, issuer, p8):
    output = run("xcrun", "altool", "--generate-jwt", "--api-key", api_key,
                 "--api-issuer", issuer, "--p8-file-path", p8)
    token = require(re.search(rb"\beyJ[\w-]+\.[\w-]+\.[\w-]+", output), "No Apple JWT").group().decode()

    def request(method, path, filters=None, data=None):
        url = "/v1/" + path
        if filters:
            url += "?" + urlencode({f"filter[{k}]": v for k, v in filters.items()})
        body = json.dumps({"data": data}) if data else None
        headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json"}
        with contextlib.closing(http.client.HTTPSConnection("api.appstoreconnect.apple.com", timeout=30)) as conn:
            conn.request(method, url, body, headers)
            response = conn.getresponse()
            payload = response.read()
            require(200 <= response.status < 300,
                    f"App Store Connect {method} {path.split('/')[0]} returned {response.status}. "
                    "Check permissions, metadata and draft submissions before retrying.")
            return json.loads(payload)["data"] if payload else None

    return request


def submit(request, version, build):
    def one(path, **filters):
        items = request("GET", path, filters=filters)
        require(len(items) == 1, f"Expected one matching {path.split('/')[-1]} resource")
        return items[0]

    app_id = one("apps", bundleId=APP)["id"]
    release = one(f"apps/{app_id}/appStoreVersions", platform="IOS", versionString=version)
    require(release["attributes"]["releaseType"] == "MANUAL",
            "Choose manual release in App Store Connect before submitting for review")
    target = one("builds", app=app_id, version=build, processingState="VALID", expired="false",
                 buildAudienceType="APP_STORE_ELIGIBLE",
                 **{"preReleaseVersion.version": version, "preReleaseVersion.platform": "IOS"})
    # Never submit an unrelated draft or silently replace a manually selected build.
    selected = request("GET", f"appStoreVersions/{release['id']}/relationships/build")
    if selected:
        require(selected["id"] == target["id"], "Another build is selected in App Store Connect")
    else:
        request("PATCH", f"appStoreVersions/{release['id']}/relationships/build",
                data={"type": "builds", "id": target["id"]})

    draft = request("POST", "reviewSubmissions", data={
        "type": "reviewSubmissions", "attributes": {"platform": "IOS"},
        "relationships": {"app": {"data": {"type": "apps", "id": app_id}}},
    })
    request("POST", "reviewSubmissionItems", data={
        "type": "reviewSubmissionItems", "relationships": {
            "reviewSubmission": {"data": {"type": "reviewSubmissions", "id": draft["id"]}},
            "appStoreVersion": {"data": {"type": "appStoreVersions", "id": release["id"]}},
        },
    })
    request("PATCH", f"reviewSubmissions/{draft['id']}", data={
        "type": "reviewSubmissions", "id": draft["id"], "attributes": {"submitted": True},
    })


def main(destination):
    require(os.environ.get("GITHUB_ACTIONS") == "true" and os.environ.get("GITHUB_REF") == "refs/heads/main"
            and os.environ.get("GITHUB_EVENT_NAME") == "workflow_dispatch", "Requires a manual dispatch on main")
    require(destination in ("internal", "testflight", "appstore"), "Unexpected release destination")
    version, build = setting("VERSION"), setting("BUILD")
    validate(version, build)
    key, issuer = setting("ASC_KEY_ID"), setting("ASC_ISSUER_ID")
    require(re.fullmatch("[A-Z0-9]{10}", key) and re.fullmatch("[A-Fa-f0-9-]{36}", issuer),
            "Expected an App Store Connect team key ID and issuer ID")
    os.umask(0o077)
    with tempfile.TemporaryDirectory() as root:
        directory = Path(root)
        p8 = directory / f"AuthKey_{key}.p8"
        p8.write_bytes(decode("ASC_KEY_P8_BASE64"))
        if destination in ("internal", "testflight"):
            upload(directory, version, build, key, issuer, p8, internal_only=destination == "internal")
        else:
            submit(apple_api(key, issuer, p8), version, build)
            print("Submitted for App Review. Release manually in App Store Connect after approval.")


if __name__ == "__main__":
    main(sys.argv[1])
