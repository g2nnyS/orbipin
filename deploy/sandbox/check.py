#!/usr/bin/env python3
"""Smoke-test two fresh guests through the production Unix socket, without API keys."""
import json
import socket
import struct

READY, EXECUTE, CALL, REPLY, FINISH = range(1, 6)


def receive(stream, expected):
    tag, length = struct.unpack("!BI", stream.read(5))
    if tag != expected or length > 2048:
        raise RuntimeError("unexpected sandbox frame")
    data = stream.read(length)
    if len(data) != length:
        raise RuntimeError("incomplete sandbox frame")
    return data


def send(stream, tag, value):
    data = json.dumps(value).encode()
    stream.write(struct.pack("!BI", tag, len(data)) + data)
    stream.flush()


for current in [1, 2]:
    with socket.socket(socket.AF_UNIX) as sock:
        sock.settimeout(10)
        sock.connect("/run/orbipin-sandbox/runner.sock")
        with sock.makefile("rwb") as stream:
            receive(stream, READY)
            send(stream, EXECUTE, {
                "Source": "export function run(ctx) {orbipin.log('ok', ctx.n + 1)}",
                "Input": {"n": current},
            })
            callback = json.loads(receive(stream, CALL))
            if callback != {"Op": "log", "Key": "ok", "Value": current + 1}:
                raise RuntimeError("unexpected sandbox callback")
            send(stream, REPLY, {"Value": None})
            if receive(stream, FINISH):
                raise RuntimeError("sandbox reported failure")
print("ok: 2 runs with host callbacks")
