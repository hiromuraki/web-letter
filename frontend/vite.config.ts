import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";

// 开发时前端跑 Vite，接口与附件仍由 Go 提供。
export default defineConfig({
  plugins: [vue()],
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8080",
      "/files": "http://127.0.0.1:8080",
    },
  },
});
