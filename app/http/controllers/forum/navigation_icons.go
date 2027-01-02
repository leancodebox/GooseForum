package forum

import (
	"encoding/json"
	"strings"

	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/resource/icons"
)

func pageIcons(payload page.Payload) map[string]json.RawMessage {
	result := make(map[string]json.RawMessage)
	switch payload.Component {
	case page.Login, page.ResetPassword, page.OIDCConsent:
		return result
	}
	add := func(name string) {
		if icon := icons.Lookup(name); icon != nil {
			result[name] = icon
		}
	}
	addMenu := func(items []page.NavItemPayload) {
		for _, item := range items {
			add(item.Icon)
		}
	}
	addCategory := func(value string) {
		if name, ok := strings.CutPrefix(value, "lucide:"); ok {
			add(name)
		}
	}
	sidebar := payload.Layout.Sidebar
	addMenu(payload.Layout.Header)
	if payload.Component == page.Admin {
		return result
	}
	addMenu(sidebar.Main)
	addMenu(sidebar.Resources)
	for _, group := range sidebar.Groups {
		addMenu(group.Items)
	}
	for _, category := range sidebar.Categories {
		addCategory(category.Icon)
	}
	switch props := payload.Props.(type) {
	case page.CategoryPageProps:
		addCategory(props.Category.Icon)
	case page.CategoriesPageProps:
		for _, category := range props.Categories {
			addCategory(category.Icon)
		}
	}
	return result
}
