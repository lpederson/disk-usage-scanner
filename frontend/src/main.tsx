import React from "react";
import ReactDOM from "react-dom/client";
import { System } from "@wailsio/runtime";
import App from "./App";
import "./app.css";

// The macOS window has an inset title bar; leave room for the traffic lights.
if (System.IsMac()) document.body.classList.add("mac");

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
