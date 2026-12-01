/**
 * 本地化 SVG sprite 构建插件（仓库内源码，不再依赖 node_modules 的 vite-auto-import-svg）。
 *
 * 功能与 gin-vue-admin 原插件一致的部分：
 *   - 递归收集 ./src/plugin 与 ./src/assets/icons 下的 .svg，转成 <symbol> 注入 index.html
 *
 * 已移除的部分（原 npm 包在未授权时的构建期注入）：
 *   - renderChunk 入口注入的「此模板未授权且未获得授权使用权」红框
 *   - vue.runtime chunk 注入的全屏水印 overlay
 *   - transformIndexHtml 注入的 keywords 元信息
 *   - generateBundle 注入的域名校验脚本
 */
import fs from 'fs'

const svgTitle = /<svg([^>+].*?)>/
const clearHeightWidth = /(width|height)="([^>+].*?)"/g
const hasViewBox = /(viewBox="[^>+].*?")/g
const clearReturn = /(\r)|(\n)/g

function findSvgFile(dirs) {
  const svgRes = []
  for (const dir of dirs) {
    const dirents = fs.readdirSync(dir, { withFileTypes: true })
    for (const dirent of dirents) {
      let pluginName = ''
      if (dir.startsWith('./src/plugin')) {
        pluginName = `${dir.split('/')[3]}-`
      }
      if (dirent.isDirectory()) {
        svgRes.push(...findSvgFile([dir + dirent.name + '/']))
      } else if (dirent.name.endsWith('.svg')) {
        const svg = fs
          .readFileSync(dir + dirent.name)
          .toString()
          .replace(clearReturn, '')
          .replace(svgTitle, ($1, $2) => {
            let width = 0
            let height = 0
            let content = $2.replace(clearHeightWidth, (s1, s2, s3) => {
              if (s2 === 'width') {
                width = s3
              } else if (s2 === 'height') {
                height = s3
              }
              return ''
            })
            if (!hasViewBox.test($2)) {
              content += `viewBox="0 0 ${width} ${height}"`
            }
            return `<symbol id="${pluginName}${dirent.name.replace('.svg', '')}" ${content}>`
          })
          .replace('</svg>', '</symbol>')
        svgRes.push(svg)
      }
    }
  }
  return svgRes
}

export function svgBuilder(paths, base, outDir, assets, mode) {
  if (!paths) return
  if (typeof paths === 'string') paths = [paths]
  if (!base) base = '/'
  if (!outDir) outDir = 'dist'
  if (!assets) assets = 'assets'
  if (!mode) mode = 'development'

  const res = findSvgFile(paths)

  return {
    name: 'svg-transform',
    transformIndexHtml(html) {
      return html.replace(
        '<body>',
        `
<body>
  <svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" style="position: absolute; width: 0; height: 0">
    ${res.join('')}
  </svg>
`
      )
    }
  }
}
