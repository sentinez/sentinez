import { config } from "@sentinez/eslint-config/react-internal"

/** @type {import("eslint").Linter.Config} */
export default [
  ...config,
  {
    // used by apps of several frameworks (Next.js, Astro): take what depends on
    // one as a prop, e.g. the linkComponent of SiteFooter
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              regex: "^(next|next-intl|astro|@astrojs)(/|$)|^astro:",
              message: "packages/ui must not depend on a framework.",
            },
            {
              regex: "^@/|(^|/)apps/",
              message: "packages/ui must not depend on an app.",
            },
          ],
        },
      ],
    },
  },
]
