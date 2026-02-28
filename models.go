package main

// Chapter 章节信息结构体
type Chapter struct {
	Title string // 章节标题
	URL   string // 章节详情页链接
}

// Comic 漫画信息结构体
type Comic struct {
	Title    string    // 漫画标题
	URL      string    // 漫画详情页链接
	Chapters []Chapter // 章节列表
}

// ImageInfo 图片信息结构体
type ImageInfo struct {
	URL      string // 图片下载链接
	PageNum  int    // 页码
	FileName string // 保存时的文件名
}
