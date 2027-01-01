package agent

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/oidcproviderservice"
)

//go:embed SKILL.md
var skillDocument []byte

//go:embed API.md
var apiDocument []byte

func (h *Handler) apiReference(c fiber.Ctx) {
	serveMarkdown(c, apiDocument)
}

func (h *Handler) skill(c fiber.Ctx) {
	serveMarkdown(c, skillDocument)
}

func serveMarkdown(c fiber.Ctx, document []byte) {
	etag := fmt.Sprintf(`"%x"`, sha256.Sum256(document))
	c.Set("ETag", etag)
	c.Set("Cache-Control", "public, max-age=300")
	if c.Get("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Set("Content-Type", "text/markdown; charset=utf-8")
	c.Status(200).Send(document)
}

func (h *Handler) site(c fiber.Ctx) {
	config := hotdataserve.GetPostingSettingsConfigCache().TextControl
	status := oidcproviderservice.Status()
	success(c, 200, fiber.Map{
		"name":       hotdataserve.GetSiteSettingsConfigCache().SiteName,
		"apiVersion": "v1", "enabled": enabled(), "contentFormat": "markdown",
		"capabilities": []string{"read", "search", "createTopic", "createPost", "editTopic", "editPost", "uploadImage", "submissions"},
		"limits": fiber.Map{
			"lengthUnit": "utf8_bytes", "minTitleLength": config.MinTitleLength, "maxTitleLength": config.MaxTitleLength,
			"minContentLength": config.MinPostLength, "maxContentLength": config.MaxPostLength,
			"maxCategories": 3, "maxPageSize": 50, "maxRequestBytes": 1 << 20,
			"maxImageBytes":      filestorage.MaxFileSize,
			"userLimitsEndpoint": "me",
		},
		"auth": fiber.Map{
			"browserAuthorizationAvailable": status.Available, "issuer": status.Issuer,
			"discoveryUrl":          baseURL() + "/oauth2/.well-known/openid-configuration",
			"authorizationEndpoint": baseURL() + "/oauth2/authorize", "tokenEndpoint": baseURL() + "/oauth2/token",
			"revocationEndpoint":     baseURL() + "/oauth2/revoke",
			"registration":           "Ask a site administrator to register an OIDC client with forum:read and S256 PKCE",
			"manualTokensEnabled":    hotdataserve.GetAgentSettingsConfigCache().ManualTokens,
			"manualTokenSettingsUrl": baseURL() + "/settings?tab=agent-tokens",
			"scopes":                 []string{"openid", "forum:read", "topics:create", "posts:create", "topics:edit", "posts:edit", "images:upload", "offline_access"},
		},
	})
}

func schemaRef(name string) fiber.Map { return fiber.Map{"$ref": "#/components/schemas/" + name} }
func stringSchema() fiber.Map         { return fiber.Map{"type": "string"} }
func objectSchema(properties fiber.Map, required ...string) fiber.Map {
	return fiber.Map{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}
func arraySchema(items any) fiber.Map { return fiber.Map{"type": "array", "items": items} }

func (h *Handler) openapi(c fiber.Ctx) {
	c.Set("Cache-Control", "no-cache")
	data, err := json.Marshal(openAPIDocument(baseURL()))
	if err != nil {
		fail(c, 500, "internal_error", "Unable to build API contract")
		return
	}
	etag := fmt.Sprintf(`"%x"`, sha256.Sum256(data))
	c.Set("ETag", etag)
	if c.Get("If-None-Match") == etag {
		c.Status(304)
		return
	}
	c.Set("Content-Type", "application/json; charset=utf-8")
	c.Status(200).Send(data)
}

func openAPIDocument(base string) fiber.Map {
	id := schemaRef("ID")
	requestID := fiber.Map{"type": "string", "format": "uuid"}
	markdownContent := fiber.Map{"type": "string", "description": "Markdown source. Use a mermaid fenced code block to include a diagram."}
	schemas := fiber.Map{
		"EditTopic":   objectSchema(fiber.Map{"title": stringSchema(), "content": markdownContent, "version": fiber.Map{"type": "integer", "minimum": 0}}, "title", "content", "version"),
		"EditPost":    objectSchema(fiber.Map{"content": markdownContent, "version": fiber.Map{"type": "integer", "minimum": 0}}, "content", "version"),
		"EditResult":  objectSchema(fiber.Map{"topicId": id, "postId": id, "version": fiber.Map{"type": "integer", "minimum": 0}, "content": stringSchema(), "sourceVersion": fiber.Map{"type": "integer"}, "moderationStatus": stringSchema(), "url": stringSchema()}, "topicId", "version", "content", "sourceVersion", "moderationStatus", "url"),
		"ID":          fiber.Map{"type": "string", "pattern": "^[1-9][0-9]*$", "description": "Positive uint64 decimal string"},
		"CreateTopic": objectSchema(fiber.Map{"title": stringSchema(), "content": markdownContent, "categoryIds": fiber.Map{"type": "array", "items": id, "minItems": 1, "maxItems": 3, "uniqueItems": true}, "clientRequestId": requestID}, "title", "content", "categoryIds", "clientRequestId"),
		"CreatePost":  objectSchema(fiber.Map{"content": markdownContent, "replyToPostId": id, "clientRequestId": requestID}, "content", "clientRequestId"),
		"Submission":  objectSchema(fiber.Map{"submissionId": id, "clientRequestId": requestID, "topicId": id, "postId": id, "postNo": fiber.Map{"type": "integer"}, "url": stringSchema(), "visible": fiber.Map{"type": "boolean"}, "moderationStatus": fiber.Map{"type": "string", "enum": []string{"none", "pending", "approved", "rejected", "denied"}}, "reused": fiber.Map{"type": "boolean"}}, "submissionId", "clientRequestId", "topicId", "postId", "visible", "moderationStatus", "reused", "postNo", "url"),
		"Error":       objectSchema(fiber.Map{"error": objectSchema(fiber.Map{"code": stringSchema(), "message": stringSchema(), "details": fiber.Map{"type": "object", "additionalProperties": true}}, "code", "message", "details"), "requestId": requestID}, "error", "requestId"),
	}
	author := objectSchema(fiber.Map{"id": id}, "id")
	stamp := fiber.Map{"type": "string", "format": "date-time"}
	schemas["Post"] = objectSchema(fiber.Map{"id": id, "topicId": id, "author": author, "postNo": fiber.Map{"type": "integer"}, "replyToPostId": fiber.Map{"type": "string", "nullable": true}, "content": stringSchema(), "contentFormat": fiber.Map{"type": "string", "enum": []string{"markdown"}}, "sourceVersion": fiber.Map{"type": "integer"}, "version": fiber.Map{"type": "integer", "minimum": 0}, "createdAt": stamp, "updatedAt": stamp, "url": stringSchema()}, "id", "topicId", "author", "postNo", "content", "contentFormat", "sourceVersion", "replyToPostId", "createdAt", "updatedAt", "url")
	schemas["Topic"] = objectSchema(fiber.Map{"id": id, "title": stringSchema(), "version": fiber.Map{"type": "integer", "minimum": 0}, "author": author, "categoryIds": arraySchema(id), "createdAt": stamp, "updatedAt": stamp, "url": stringSchema(), "capabilities": objectSchema(fiber.Map{"reply": fiber.Map{"type": "boolean"}}, "reply"), "firstPost": schemaRef("Post")}, "id", "title", "author", "categoryIds", "createdAt", "updatedAt", "url", "capabilities")
	schemas["Category"] = objectSchema(fiber.Map{"id": id, "name": stringSchema(), "description": stringSchema(), "slug": stringSchema(), "capabilities": objectSchema(fiber.Map{"createTopic": fiber.Map{"type": "boolean"}, "reply": fiber.Map{"type": "boolean"}}, "createTopic", "reply")}, "id", "name", "description", "slug", "capabilities")
	schemas["Me"] = objectSchema(fiber.Map{"id": id, "username": stringSchema(), "clientId": stringSchema(), "scopes": arraySchema(stringSchema()), "canWrite": fiber.Map{"type": "boolean"}, "restriction": stringSchema(), "limits": fiber.Map{"type": "object", "additionalProperties": true}, "registrationCooldown": objectSchema(fiber.Map{"minPostAccountAgeMinutes": fiber.Map{"type": "integer", "minimum": 0}, "minUploadAccountAgeMinutes": fiber.Map{"type": "integer", "minimum": 0}}, "minPostAccountAgeMinutes", "minUploadAccountAgeMinutes"), "communityUploadRoleExempt": fiber.Map{"type": "boolean"}}, "id", "username", "clientId", "scopes", "canWrite", "restriction", "limits", "registrationCooldown", "communityUploadRoleExempt")
	schemas["SubmissionSummary"] = objectSchema(fiber.Map{"submissionId": id, "topicId": id, "clientRequestId": requestID}, "submissionId", "topicId", "clientRequestId")
	schemas["UploadImage"] = objectSchema(fiber.Map{"file": fiber.Map{"type": "string", "format": "binary"}}, "file")
	schemas["Image"] = objectSchema(fiber.Map{"url": stringSchema(), "filename": stringSchema(), "size": fiber.Map{"type": "integer", "minimum": 1}}, "url", "filename", "size")
	schemas["TopicDetail"] = fiber.Map{"allOf": []any{schemaRef("Topic"), fiber.Map{"type": "object", "required": []string{"firstPost"}}}}
	schemas["CursorPagination"] = objectSchema(fiber.Map{"hasMore": fiber.Map{"type": "boolean"}, "nextCursor": stringSchema()}, "hasMore", "nextCursor")
	schemas["SearchPagination"] = objectSchema(fiber.Map{"hasMore": fiber.Map{"type": "boolean"}, "page": fiber.Map{"type": "integer", "minimum": 1}}, "hasMore", "page")
	security := func(scope string) []fiber.Map {
		return []fiber.Map{{"oauth": []string{"openid", scope}}, {"manualToken": []string{}}}
	}
	param := func(name, in string, schema any, required bool) fiber.Map {
		return fiber.Map{"name": name, "in": in, "required": required, "schema": schema}
	}
	paths := fiber.Map{}
	type operation struct {
		path, method, name, scope, response, body string
		anonymous, list                           bool
		params                                    []fiber.Map
	}
	listParams := []fiber.Map{param("limit", "query", fiber.Map{"type": "integer", "minimum": 1, "maximum": 50, "default": 20}, false), param("cursor", "query", stringSchema(), false)}
	ops := []operation{
		{path: "/topics/{topicId}", method: "patch", name: "editTopic", scope: "topics:edit", response: "EditResult", body: "EditTopic"},
		{path: "/posts/{postId}", method: "patch", name: "editPost", scope: "posts:edit", response: "EditResult", body: "EditPost"},
		{path: "/site", method: "get", name: "getSite", anonymous: true, response: "Site"},
		{path: "/me", method: "get", name: "getMe", scope: "forum:read", response: "Me"},
		{path: "/categories", method: "get", name: "listCategories", scope: "forum:read", anonymous: true, list: true, response: "Category"},
		{path: "/topics", method: "get", name: "listTopics", scope: "forum:read", anonymous: true, list: true, response: "Topic", params: append(append([]fiber.Map{}, listParams...), param("categoryId", "query", id, false), param("sort", "query", fiber.Map{"type": "string", "enum": []string{"newest"}}, false))},
		{path: "/topics/{topicId}", method: "get", name: "getTopic", scope: "forum:read", anonymous: true, response: "TopicDetail"},
		{path: "/topics/{topicId}/posts", method: "get", name: "listPosts", scope: "forum:read", anonymous: true, list: true, response: "Post", params: listParams},
		{path: "/posts/{postId}", method: "get", name: "getPost", scope: "forum:read", anonymous: true, response: "Post"},
		{path: "/search", method: "get", name: "searchTopics", scope: "forum:read", anonymous: true, list: true, response: "Topic", params: []fiber.Map{param("q", "query", fiber.Map{"type": "string", "maxLength": 500}, true), param("page", "query", fiber.Map{"type": "integer", "minimum": 1, "maximum": 1000, "default": 1}, false), listParams[0], param("sort", "query", fiber.Map{"type": "string", "enum": []string{"relevance", "new", "updated"}, "default": "relevance"}, false)}},
		{path: "/topics", method: "post", name: "createTopic", scope: "topics:create", response: "Submission", body: "CreateTopic"},
		{path: "/topics/{topicId}/posts", method: "post", name: "createPost", scope: "posts:create", response: "Submission", body: "CreatePost"},
		{path: "/images", method: "post", name: "uploadImage", scope: "images:upload", response: "Image", body: "UploadImage"},
		{path: "/me/submissions", method: "get", name: "listSubmissions", scope: "forum:read", list: true, response: "SubmissionSummary", params: append(append([]fiber.Map{}, listParams...), param("clientRequestId", "query", requestID, false))},
		{path: "/me/submissions/{submissionId}", method: "get", name: "getSubmission", scope: "forum:read", response: "Submission"},
	}
	limitFields := fiber.Map{"lengthUnit": fiber.Map{"type": "string", "enum": []string{"utf8_bytes"}}, "userLimitsEndpoint": stringSchema()}
	for _, key := range []string{"minTitleLength", "maxTitleLength", "minContentLength", "maxContentLength", "maxCategories", "maxPageSize", "maxRequestBytes", "maxImageBytes"} {
		limitFields[key] = fiber.Map{"type": "integer", "minimum": 0}
	}
	authFields := fiber.Map{"browserAuthorizationAvailable": fiber.Map{"type": "boolean"}, "manualTokensEnabled": fiber.Map{"type": "boolean"}, "scopes": arraySchema(stringSchema())}
	for _, key := range []string{"issuer", "discoveryUrl", "authorizationEndpoint", "tokenEndpoint", "revocationEndpoint", "registration", "manualTokenSettingsUrl"} {
		authFields[key] = stringSchema()
	}
	schemas["Site"] = objectSchema(fiber.Map{"name": stringSchema(), "apiVersion": stringSchema(), "enabled": fiber.Map{"type": "boolean"}, "contentFormat": stringSchema(), "capabilities": arraySchema(stringSchema()), "auth": objectSchema(authFields, "browserAuthorizationAvailable", "manualTokensEnabled", "issuer", "discoveryUrl", "authorizationEndpoint", "tokenEndpoint", "revocationEndpoint", "registration", "manualTokenSettingsUrl", "scopes"), "limits": objectSchema(limitFields, "lengthUnit", "minTitleLength", "maxTitleLength", "minContentLength", "maxContentLength", "maxCategories", "maxPageSize", "maxRequestBytes", "maxImageBytes", "userLimitsEndpoint")}, "name", "apiVersion", "enabled", "contentFormat", "capabilities", "auth", "limits")
	errorDescriptions := map[string]string{"400": "Invalid request", "401": "Authentication required or invalid token", "403": "Insufficient scope or permission", "404": "Resource unavailable", "409": "clientRequestId or content version conflict", "410": "Submission deleted", "413": "Request or image exceeds its size limit", "422": "Invalid content, image or categories", "429": "Rate limit, quota or cooldown", "500": "Internal error", "503": "Service unavailable"}
	sharedResponses := fiber.Map{}
	for status, description := range errorDescriptions {
		response := fiber.Map{"description": description, "content": fiber.Map{"application/json": fiber.Map{"schema": schemaRef("Error")}}}
		if status == "429" {
			response["headers"] = fiber.Map{"Retry-After": fiber.Map{"schema": stringSchema(), "description": "Seconds to wait, when known"}}
		}
		sharedResponses["Error"+status] = response
	}
	operationErrors := map[string][]string{
		"editTopic": {"400", "404", "409", "413", "422", "500"}, "editPost": {"400", "404", "409", "413", "422", "500"},
		"listCategories": {"500"}, "listTopics": {"400", "500"}, "getTopic": {"400", "404", "500"},
		"listPosts": {"400", "404", "500"}, "getPost": {"400", "404", "500"}, "searchTopics": {"400", "500"},
		"createTopic": {"400", "404", "409", "410", "413", "422", "500"}, "createPost": {"400", "404", "409", "410", "413", "422", "500"},
		"uploadImage":     {"400", "413", "422", "500"},
		"listSubmissions": {"400", "404", "410", "500"}, "getSubmission": {"400", "404", "410", "500"},
	}
	for _, op := range ops {
		data := any(schemaRef(op.response))
		if op.list {
			data = arraySchema(data)
		}
		props := fiber.Map{"data": data, "requestId": requestID}
		if len(op.params) > 0 && op.list {
			pagination := "CursorPagination"
			if op.name == "searchTopics" {
				pagination = "SearchPagination"
			}
			props["pagination"] = schemaRef(pagination)
		}
		required := []string{"data", "requestId"}
		if props["pagination"] != nil {
			required = append(required, "pagination")
		}
		var result any = objectSchema(props, required...)
		if op.name == "listSubmissions" {
			result = fiber.Map{"oneOf": []any{result, objectSchema(fiber.Map{"data": schemaRef("Submission"), "requestId": requestID}, "data", "requestId")}}
		}
		response := fiber.Map{"description": "Success", "content": fiber.Map{"application/json": fiber.Map{"schema": result}}}
		responses := fiber.Map{"200": response}
		if op.method == "post" {
			responses["201"] = response
		}
		if op.name != "getSite" {
			for _, status := range append([]string{"401", "403", "429", "503"}, operationErrors[op.name]...) {
				responses[status] = fiber.Map{"$ref": "#/components/responses/Error" + status}
			}
		}
		sec := security(op.scope)
		if op.scope == "" {
			sec = nil
		}
		if op.anonymous {
			sec = append(sec, fiber.Map{})
		}
		params := append([]fiber.Map{}, op.params...)
		for _, name := range []string{"topicId", "postId", "submissionId"} {
			if containsPathParam(op.path, name) {
				params = append(params, param(name, "path", id, true))
			}
		}
		entry := fiber.Map{"operationId": op.name, "security": sec, "parameters": params, "responses": responses}
		if op.body != "" {
			entry["requestBody"] = fiber.Map{"required": true, "content": fiber.Map{"application/json": fiber.Map{"schema": schemaRef(op.body)}}}
		}
		if op.name == "uploadImage" {
			delete(responses, "200")
			entry["requestBody"] = fiber.Map{"required": true, "content": fiber.Map{"multipart/form-data": fiber.Map{"schema": schemaRef(op.body)}}}
		}
		if paths[op.path] == nil {
			paths[op.path] = fiber.Map{}
		}
		paths[op.path].(fiber.Map)[op.method] = entry
	}
	return fiber.Map{"openapi": "3.0.3", "info": fiber.Map{"title": "GooseForum Agent API", "version": "1.0.0", "description": "Quick reference: API.md. OAuth uses S256 PKCE. Operation scopes also apply to manual tokens; ID tokens and cookies are not API credentials."}, "externalDocs": fiber.Map{"url": base + "/api/agent/v1/API.md"}, "servers": []fiber.Map{{"url": base + "/api/agent/v1"}}, "paths": paths, "components": fiber.Map{"schemas": schemas, "responses": sharedResponses, "securitySchemes": fiber.Map{"oauth": fiber.Map{"type": "oauth2", "flows": fiber.Map{"authorizationCode": fiber.Map{"authorizationUrl": base + "/oauth2/authorize", "tokenUrl": base + "/oauth2/token", "scopes": fiber.Map{"openid": "Confirm identity", "forum:read": "Read accessible forum content", "topics:create": "Publish topics", "topics:edit": "Edit own topics", "posts:edit": "Edit own replies", "posts:create": "Reply to topics", "images:upload": "Upload images", "offline_access": "Refresh access after expiry"}}}}, "manualToken": fiber.Map{"type": "http", "scheme": "bearer"}}}}
}

func containsPathParam(path, name string) bool {
	for i := 0; i+len(name)+2 <= len(path); i++ {
		if path[i:i+len(name)+2] == "{"+name+"}" {
			return true
		}
	}
	return false
}
