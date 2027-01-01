package controllers

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"text/template"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gorilla/feeds"
	"github.com/leancodebox/GooseForum/app/bundles/localcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/postservice"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
)

//go:embed templ/robots.txt
var robotsTxt string

//go:embed templ/sitemap.xml.tmpl
var sitemapTpl string

const seoXMLCacheTTL = 10 * time.Second
const defaultFaviconPath = "/static/pic/icon.webp"

var seoXMLCache = localcache.New[string]("seo-xml", cacheconfig.Current().SEOXML)

// RenderFavicon keeps the conventional favicon URL stable while allowing the
// image itself to be managed through the site settings.
func RenderFavicon(c fiber.Ctx) {
	c.Set("Cache-Control", "no-cache")
	site := hotdataserve.GetSiteSettingsConfigCache()
	icon := site.SiteLogo
	if site.SiteIcon != nil && site.SiteIcon.Favicon != "" {
		icon = site.SiteIcon.Favicon
	}
	c.Redirect().Status(http.StatusTemporaryRedirect).To(faviconLocation(icon))
}

func faviconLocation(siteLogo string) string {
	location := strings.TrimSpace(siteLogo)
	if location == "" || location == "/favicon.ico" {
		return defaultFaviconPath
	}
	return location
}

// RenderRobotsTxt renders robots.txt.
func RenderIndexNowKey(c fiber.Ctx) {
	cfg := hotdataserve.GetSEOConfigCache().IndexNow
	c.Set("Cache-Control", "no-store")
	if !cfg.Enabled || cfg.Key == "" {
		c.Status(http.StatusNotFound)
		return
	}
	c.Status(http.StatusOK).SendString(cfg.Key)
}

func RenderRobotsTxt(c fiber.Ctx) {
	host := component.GetBaseUri(c)
	c.Set("Content-Type", "text/plain")
	c.Status(http.StatusOK).SendString(fmt.Sprintf(robotsTxt, host, host))
}

type SitemapURL struct {
	Loc      string
	Lastmod  string
	Priority float64
}

// RenderSitemapXml renders sitemap.xml.
func RenderSitemapXml(c fiber.Ctx) {
	host := component.GetBaseUri(c)
	if !cacheableSEOHost(host) {
		xml, err := buildSitemapXML(host)
		if err != nil {
			c.Status(http.StatusInternalServerError).SendString("Sitemap build error")
			return
		}
		c.Set("Content-Type", "application/xml; charset=utf-8")
		c.Set("Cache-Control", "public, max-age=10")
		c.Status(http.StatusOK).SendString(xml)
		return
	}
	xml, err := seoXMLCache.GetOrLoad(c.Context(), "sitemap:"+host, seoXMLCacheTTL, func(context.Context) (string, error) {
		return buildSitemapXML(host)
	})
	if err != nil {
		c.Status(http.StatusInternalServerError).SendString("Sitemap build error")
		return
	}

	c.Set("Content-Type", "application/xml; charset=utf-8")
	c.Set("Cache-Control", "public, max-age=10")
	c.Status(http.StatusOK).SendString(xml)
}

func buildSitemapXML(host string) (string, error) {
	snapshot, err := accesscontrol.Resolve(0)
	if err != nil {
		return "", fmt.Errorf("resolve guest access for sitemap: %w", err)
	}
	list, err := topics.GetLatestPublishedForAudience(5000, snapshot.ReadableCategoryIDs(), true)
	if err != nil {
		return "", err
	}

	tpl, err := template.New("sitemap").Parse(sitemapTpl)
	if err != nil {
		return "", err
	}

	var sitemaps []SitemapURL
	for _, topic := range list {
		lastModified := topic.CreatedAt
		if topic.LastPostedAt != nil && !topic.LastPostedAt.IsZero() {
			lastModified = *topic.LastPostedAt
		}
		sitemaps = append(sitemaps, SitemapURL{
			Loc:      host + urlconfig.PostDetail(topic.Id),
			Lastmod:  lastModified.Format(time.RFC3339),
			Priority: 0.7,
		})
	}
	categories := hotdataserve.GetCategory()
	for _, cat := range categories {
		if cat == nil || !snapshot.CanReadCategory(cat.Id) {
			continue
		}
		slug := cat.Slug
		if slug == "" {
			slug = cat.Name
		}
		sitemaps = append(sitemaps, SitemapURL{
			Loc:      host + urlconfig.Category(slug, cat.Id),
			Lastmod:  cat.UpdatedAt.Format(time.RFC3339),
			Priority: 0.8,
		})
	}

	sitemaps = append(sitemaps, []SitemapURL{
		{
			Loc:      host + "/categories",
			Priority: 0.8,
		},
		{
			Loc:      host + "/members",
			Priority: 0.7,
		},
		{
			Loc:      host + urlconfig.Links(),
			Priority: 0.8,
		},
		{
			Loc:      host + urlconfig.Home(),
			Priority: 1,
		}}...)

	data := fiber.Map{
		"Sitemaps": sitemaps,
	}

	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func RenderRss(c fiber.Ctx) {
	host := component.GetBaseUri(c)
	if !cacheableSEOHost(host) {
		rssString, err := buildRSSXML(host)
		if err != nil {
			c.Status(http.StatusInternalServerError).SendString("Error generating RSS feed")
			return
		}
		c.Set("Content-Type", "application/xml; charset=utf-8")
		c.Set("Cache-Control", "public, max-age=10")
		c.Status(http.StatusOK).SendString(rssString)
		return
	}
	rssString, err := seoXMLCache.GetOrLoad(c.Context(), "rss:"+host, seoXMLCacheTTL, func(context.Context) (string, error) {
		return buildRSSXML(host)
	})
	if err != nil {
		c.Status(http.StatusInternalServerError).SendString("Error generating RSS feed")
		return
	}

	c.Set("Content-Type", "application/xml; charset=utf-8")
	c.Set("Cache-Control", "public, max-age=10")
	c.Status(http.StatusOK).SendString(rssString)
}

func cacheableSEOHost(host string) bool {
	if len(host) == 0 || len(host) > 128 {
		return false
	}
	if strings.ContainsAny(host, " \t\r\n") {
		return false
	}
	parsed, err := url.Parse(host)
	return err == nil && parsed.Scheme != "" && parsed.Host != ""
}

func buildRSSXML(host string) (string, error) {
	settingConfig := hotdataserve.GetSiteSettingsConfigCache()
	snapshot, err := accesscontrol.Resolve(0)
	if err != nil {
		return "", fmt.Errorf("resolve guest access for rss: %w", err)
	}
	topicList, err := topics.GetLatestPublishedForAudience(100, snapshot.ReadableCategoryIDs(), true)
	if err != nil {
		return "", err
	}
	firstPostIDs := make([]uint64, 0, len(topicList))
	for _, topic := range topicList {
		if topic != nil && topic.FirstPostId > 0 {
			firstPostIDs = append(firstPostIDs, topic.FirstPostId)
		}
	}
	firstPostMap := posts.GetMapByIds(firstPostIDs)

	feedUpdated := time.Now()
	if len(topicList) > 0 {
		feedUpdated = topicList[0].UpdatedAt
		if feedUpdated.IsZero() {
			feedUpdated = topicList[0].CreatedAt
		}
	}

	feed := &feeds.Feed{
		Title:       settingConfig.SiteName,
		Link:        &feeds.Link{Href: host},
		Description: settingConfig.SiteDescription,
		Author:      &feeds.Author{Name: settingConfig.SiteName, Email: settingConfig.SiteEmail},
		Created:     feedUpdated,
		Updated:     feedUpdated,
	}

	for _, item := range topicList {
		firstPost := firstPostMap[item.FirstPostId]
		itemURL := host + urlconfig.PostDetail(item.Id)

		feed.Items = append(feed.Items, &feeds.Item{
			Title:       item.Title,
			Link:        &feeds.Link{Href: itemURL},
			Description: item.Excerpt,
			Content:     postservice.EnsureRenderedHTML(firstPost),
			Id:          itemURL,
			Created:     item.CreatedAt,
			Updated:     item.UpdatedAt,
		})
	}

	rssString, err := feed.ToRss()
	if err != nil {
		return "", err
	}

	return rssString, nil
}
