package riotclient

import "strings"

// platformNames maps the platform id reported by
// /rso-auth/v1/authorization (currentPlatformId) to the Chinese server name.
// Unknown ids are returned unchanged: a raw code is better than a wrong name.
// Table cross-checked against LeagueAkari's platform-names.ts (MIT).
var platformNames = map[string]string{
	"HN1":   "艾欧尼亚",
	"HN2":   "祖安",
	"HN3":   "诺克萨斯",
	"HN4":   "班德尔城",
	"HN5":   "皮尔特沃夫",
	"HN6":   "战争学院",
	"HN7":   "巨神峰",
	"HN8":   "雷瑟守备",
	"HN9":   "裁决之地",
	"HN10":  "黑色玫瑰",
	"HN11":  "暗影岛",
	"HN12":  "钢铁烈阳",
	"HN13":  "水晶之痕",
	"HN14":  "均衡教派",
	"HN15":  "影流",
	"HN16":  "守望之海",
	"HN17":  "征服之海",
	"HN18":  "卡拉曼达",
	"HN19":  "皮城警备",
	"WT1":   "比尔吉沃特",
	"WT2":   "德玛西亚",
	"WT3":   "弗雷尔卓德",
	"WT4":   "无畏先锋",
	"WT5":   "恕瑞玛",
	"WT6":   "扭曲丛林",
	"WT7":   "巨龙之巢",
	"EDU1":  "教育网",
	"BGP1":  "男爵领域",
	"BGP2":  "峡谷之巅",
	"NJ100": "联盟一区",
	"GZ100": "联盟二区",
	"CQ100": "联盟三区",
	"TJ100": "联盟四区",
	"TJ101": "联盟五区",
	// 国际服只收录确认过的，其余原样显示。
	"KR":  "韩服",
	"TW2": "台服",
}

// PlatformName turns a platform id into the name players use. Empty ids and
// unknown ids come back as they are.
func PlatformName(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if name, ok := platformNames[strings.ToUpper(id)]; ok {
		return name
	}
	return id
}
