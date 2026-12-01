import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import starlightLinksValidator from "starlight-links-validator";
import { architecturePath, base, nav, origin, repository } from "./site-config.mjs";

export default defineConfig({
  site: origin,
  base,
  integrations: [
    starlight({
      title: "Agentic Office",
      // The mark and the colours of the demo videos (src/styles/theme.css).
      logo: { src: "./media/logo.svg", alt: "" },
      // A square icon for the tab of a browser. Safari shows no SVG icon, so there is a PNG too.
      favicon: "/media/favicon.svg",
      head: [
        { tag: "link", attrs: { rel: "icon", type: "image/png", sizes: "32x32", href: `${base}/media/favicon.png` } },
        { tag: "link", attrs: { rel: "apple-touch-icon", href: `${base}/media/apple-touch-icon.png` } },
      ],
      customCss: ["./src/styles/theme.css"],
      description:
        "A headless office for teams of humans and agents: user guide, command reference, developer documentation and architecture.",
      social: [{ icon: "github", label: "GitHub", href: repository }],
      sidebar: [
        ...nav,
        // Not a Starlight page: the output of "arc42 build", added after the site build.
        { label: "Architecture", link: `/${architecturePath}/`, attrs: { target: "_blank", rel: "noopener" } },
      ],
      plugins: [
        // A broken link or anchor fails the build. The architecture is not part of the Astro site.
        starlightLinksValidator({
          errorOnRelativeLinks: false,
          exclude: [`${base}/${architecturePath}/`, `${base}/${architecturePath}/**`],
        }),
      ],
    }),
  ],
});
