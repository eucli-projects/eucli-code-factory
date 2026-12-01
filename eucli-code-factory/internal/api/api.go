// Package api 是由 api/openapi.yaml 生成的接口代码，服务器与客户端共同引用。
// 生成的文件不手工修改，接口变化时修改 openapi.yaml 后重新生成。
package api

//go:generate go tool oapi-codegen -config ../../api/oapi-codegen.yaml ../../api/openapi.yaml

// APIVersion 是接口版本。接口出现不兼容的变化时加一；服务器与客户端不一致时直接报错。
const APIVersion = "4"

// VersionHeader 是携带接口版本的请求头。
const VersionHeader = "X-Eucli-Api-Version"
