import rawTokens from "../../../design/tokens.json";

/**
 * 设计 token 的 TypeScript 入口。
 * 单一来源是项目根目录的 design/tokens.json（与 admin-web 的配色值一致）；
 * 本文件只做类型化 re-export，任何页面/组件不得硬编码颜色。
 */
export type DesignTokens = typeof rawTokens;
export const tokens = rawTokens as DesignTokens;

export const colors = tokens.color;
export const radii = tokens.radius;
export const motion = tokens.motion;
export const fonts = tokens.font;
