package hotdataserve

import "github.com/leancodebox/GooseForum/app/models/forum/pageConfig"

func LoadAgentSettings() (pageConfig.AgentSettingsConfig, error) {
	p := currentPageConfigs()
	return p.agent, p.agentErr
}
func GetAgentSettingsConfigCache() pageConfig.AgentSettingsConfig {
	v, e := LoadAgentSettings()
	if e != nil {
		return pageConfig.AgentSettingsConfig{}
	}
	return v
}
