/** @type {import('next').NextConfig} */
const nextConfig = {
  transpilePackages: ["@sentinez/ui", "@sentinez/proto"],
  assetPrefix: "",
  sassOptions: {},
  // the videos never change: a new cut goes to a new version folder
  headers: async () => [
    {
      source: "/videos/:path*",
      headers: [
        { key: "Cache-Control", value: "public, max-age=31536000, immutable" },
        { key: "Access-Control-Allow-Origin", value: "*" },
      ],
    },
    {
      source: "/videos/:path*/:segment([^/]+\\.m4s)",
      headers: [{ key: "Content-Type", value: "video/iso.segment" }],
    },
  ],
}

export default nextConfig
