# 漫画下载器 README

## 项目简介

这是一个基于 Go 语言开发的漫画下载器，专门用于从 comic.acgn.cc 网站下载漫画。该项目支持搜索漫画、选择章节以及批量下载漫画图片等功能。

## 功能特性

1. **漫画搜索**：支持通过关键词搜索漫画
2. **章节选择**：可以查看漫画的所有章节，并选择需要下载的章节
3. **批量下载**：支持批量下载选中的章节图片
4. **文件管理**：自动创建目录结构，按章节组织下载的图片
5. **文件名处理**：自动处理文件名，移除非法字符

## 使用方法

### 安装依赖

在运行项目前，需要确保已安装 Go 环境，并安装必要的依赖：

```bash
go get github.com/PuerkitoBio/goquery
```

### 运行程序

1. 编译并运行程序：
```bash
go run main.go
```

2. 或者编译为可执行文件：
```bash
go build -o comic_downloader main.go
```

### 使用流程

1. 运行程序后，输入要搜索的漫画关键词
2. 从搜索结果中选择要下载的漫画
3. 查看该漫画的章节列表
4. 选择要下载的章节（可以选择多个章节）
5. 程序将自动下载所选章节的所有图片

## 代码结构

项目主要包含以下功能模块：

- [main.go](main.go)：主程序入口，包含交互式命令行界面
- [searchComics](main.go)：搜索漫画功能
- [downloadComic](main.go)：下载漫画功能
- [downloadChapters](main.go)：下载章节功能
- [scrapeComics](main.go)：爬取漫画列表
- [getChapters](main.go)：获取章节列表
- [getChapterImages](main.go)：获取章节图片列表
- [downloadImage](main.go)：下载单张图片
- [sanitizeFilename](main.go)：处理文件名，移除非法字符

## 注意事项

1. 请遵守网站的 robots.txt 规定和使用条款
2. 请勿频繁请求，以免对服务器造成压力
3. 下载的漫画仅供个人学习使用，请勿用于商业用途

## 许可证

本项目仅供学习和研究使用。

## 贡献

欢迎提交 Issue 和 Pull Request 来改进这个项目。