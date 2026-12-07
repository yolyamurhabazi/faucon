"use client";

import Image, { type ImageProps } from "next/image";
import { useState, type ReactNode } from "react";

type ResilientImageProps = Omit<ImageProps, "onError"> & { fallback: ReactNode };

export function ResilientImage({ fallback, alt, ...imageProps }: ResilientImageProps) {
  const [failed, setFailed] = useState(false);
  if (failed || !imageProps.src) return <>{fallback}</>;
  return <Image {...imageProps} alt={alt} onError={() => setFailed(true)} />;
}
