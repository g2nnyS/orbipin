import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { setDocumentLang } from "./lib/i18n";
import "./index.css";

setDocumentLang();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
