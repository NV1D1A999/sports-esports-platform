/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  // VPS 部署用：经 Caddy 路径前缀（如 /sports）对外提供服务时，
  // 构建时传 NEXT_BASE_PATH=/sports；不传则为空，本地行为完全不变。
  // output standalone：打出自包含 server.js + static，供服务器部署，
  // 不用把整个 node_modules 搬上服务器（2 GiB 小内存 VPS 的要求）。
  basePath: process.env.NEXT_BASE_PATH || "",
  output: "standalone",
  // PWA: 让 manifest 与 service worker 走静态文件，不经过页面路由。
  async headers() {
    return [
      {
        source: "/sw.js",
        headers: [{ key: "Cache-Control", value: "no-cache" }],
      },
    ];
  },
};

module.exports = nextConfig;
