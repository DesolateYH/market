/**
 * The one wording of the disclaimer, for every surface that needs it.
 *
 * It used to be asked of the model itself — every report spent tokens writing
 * the same sentence, and the sentence drifted. The prompts no longer ask, so
 * this is where it comes from: `AIDisclaimer` puts it on screen, and
 * `reportForExport` puts it in a file that leaves the app.
 */
export const AI_DISCLAIMER =
  '本报告由 AI 依据公开行情与资讯生成，仅供参考，不构成投资建议；数据可能延迟或有误，请自行核实。'

/** The phrase every version of this sentence has contained. */
export const DISCLAIMER_MARKER = '不构成投资建议'
