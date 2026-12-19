import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import App from "@/App";
import { appConfig, localizedAppDescription } from "@/config/app";
import "@/styles/index.css";

document.title = appConfig.name;
const favicon = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
if (favicon) favicon.href = appConfig.favicon;
const description = document.querySelector<HTMLMetaElement>(
  'meta[name="description"]',
);
if (description) description.content = localizedAppDescription();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
