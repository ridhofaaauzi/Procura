import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Static-first export agar dapat di-deploy murah ke CDN (Cloudflare Pages, Vercel, atau Nginx).
  output: "export",
  images: {
    unoptimized: true,
  },
};

export default nextConfig;
