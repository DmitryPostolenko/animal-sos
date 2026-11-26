import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../styles.css";
import { AccountDeletionPage } from "./AccountDeletionPage";

const root = document.getElementById("root");
if (!root) {
  throw new Error("Account deletion root element is missing");
}

createRoot(root).render(
  <StrictMode>
    <AccountDeletionPage />
  </StrictMode>,
);
