import { defineConfig } from "vite";

export default defineConfig(({ mode }) => {
  if (mode === "deletion-web") {
    return {
      publicDir: false,
      build: {
        outDir: "dist-deletion",
        sourcemap: false,
        rolldownOptions: {
          input: "account-deletion.html",
          output: {
            entryFileNames: "assets/account-deletion-[hash:8].js",
            assetFileNames: "assets/account-deletion-[hash:8][extname]",
          },
        },
      },
    };
  }
  return {
    build: {
      rolldownOptions: {
        input: ["index.html", "account-deletion.html"],
      },
    },
  };
});
