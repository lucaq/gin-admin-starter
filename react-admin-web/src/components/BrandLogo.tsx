import { useState } from "react";

import { appConfig } from "@/config/app";
import { useThemedBrandAsset } from "@/styles/brandAssets";

export function BrandLogo({ large = false }: { large?: boolean }) {
  const src = useThemedBrandAsset("logo", appConfig.logo);
  const [failedSrc, setFailedSrc] = useState("");

  if (!src || failedSrc === src) {
    return (
      <span className={`brand-mark${large ? " brand-mark--large" : ""}`}>
        {appConfig.mark}
      </span>
    );
  }

  return (
    <img
      className={`brand-logo${large ? " brand-logo--large" : ""}`}
      src={src}
      alt={appConfig.name}
      onError={() => setFailedSrc(src)}
    />
  );
}
