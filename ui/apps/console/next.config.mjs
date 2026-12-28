import createNextIntlPlugin from 'next-intl/plugin';

const withNextIntl = createNextIntlPlugin('./i18n/request.ts');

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
  ],
  redirects: () => {
    return [
      {
        source: "/",
        destination: "/auth",
        permanent: true
      },
      {
        source: "/d/console",
        destination: "/d/console/domain",
        permanent: true
      },
      // the members moved to the settings: bookmarks and recent pages
      {
        source: "/d/console/member/:path*",
        destination: "/d/setting/member/:path*",
        permanent: false
      }
    ]
  }
}

export default withNextIntl(nextConfig)
