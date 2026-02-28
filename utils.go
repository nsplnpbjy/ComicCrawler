package main

import (
	"regexp"
	"strings"
)

// isLikelyNotChapterTitle 判断标题是否明显不是章节
// 用于过滤掉"上一页"、"下一页"、"随机漫画"等干扰项
func isLikelyNotChapterTitle(title string) bool {
	t := strings.ToLower(title)

	// 定义明显不是章节的关键词列表
	notChapterKeywords := []string{
		"随机漫画", "漫画评论", "上一页", "下一页",
		"上一話", "下一話", "上一话", "下一话",
		"相关漫画", "作者", "分类", "标签", "百科", "简介",
	}

	for _, kw := range notChapterKeywords {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

// sanitizeFileName 清理文件名，移除不允许的字符
// 防止创建文件时因特殊字符报错
func sanitizeFileName(name string) string {
	// 匹配 Windows/Linux 不支持的文件名字符
	re := regexp.MustCompile(`[<>:"/\\|?*]`)
	name = re.ReplaceAllString(name, "_")
	name = strings.TrimSpace(name)

	// 限制文件名长度，防止路径过长问题
	if len(name) > 200 {
		name = name[:200]
	}
	return name
}

// isValidComicURL 校验输入的 URL 是否为合法的漫画详情页
func isValidComicURL(input string) bool {
	return strings.Contains(input, "comic.acgn.cc") && strings.Contains(input, "manhua-")
}
