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
      favicon: "/media/logo.svg",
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
