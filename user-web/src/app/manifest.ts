import type { MetadataRoute } from "next";

// basePath 部署时（如 /sports）：manifest 的地址也要跟前缀，
// 否则手机“添加到主屏幕”会指向根路径。本地不传该变量时为空，行为不变。
const base = process.env.NEXT_BASE_PATH || "";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "体育电竞 · 赛事信息与虚拟积分模拟",
    short_name: "体育电竞",
    description:
      "体育与电竞赛事信息展示、虚拟积分模拟。无真实授权数据源时只显示空状态。",
    start_url: `${base}/`,
    scope: `${base}/`,
    display: "standalone",
    orientation: "portrait",
    background_color: "#05070D",
    theme_color: "#05070D",
    lang: "zh-CN",
    icons: [
      { src: `${base}/icons/icon-192.png`, sizes: "192x192", type: "image/png" },
      { src: `${base}/icons/icon-512.png`, sizes: "512x512", type: "image/png" },
      {
        src: `${base}/icons/icon-512.png`,
        sizes: "512x512",
        type: "image/png",
        purpose: "maskable",
      },
    ],
  };
}
