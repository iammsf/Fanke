package app

import "net"

// cnIPv6CIDRs 收录中国大陆主要 IPv6 分配网段（APNIC 官方分配）：
// 三大运营商（电信 240e::/18、联通 2408:8000::/20、移动 2409:8000::/20）覆盖绝大部分家宽与 5G 终端，
// 同时包含中国广电、教育网 CERNET/科技网与国内主要云厂商（刻意排除 240b:4000::/22 等境外云段）。
var cnIPv6CIDRs = []string{
	"240e::/18",      // 中国电信 China Telecom
	"2408:8000::/20", // 中国联通 China Unicom
	"2409:8000::/20", // 中国移动 China Mobile
	"240a:4000::/21", // 中国广电 China Broadnet
	"240a:8000::/21", // 中国铁通 / 移动
	"240c:c000::/20", // 中国教育网 CERNET
	"240a:a000::/20", // 中国教育网 CERNET
	"2001:250::/31",  // 教育网高校
	"2001:da8::/31",  // 教育网高校
	"2400:dd00::/28", // 中国科技网 CSTNET
	"2001:4510::/29", // 长城宽带
	"2408:4000::/22", // 阿里云中国内地
	"2400:3200::/32", // 阿里云中国内地
	"240f:4000::/24", // 腾讯云中国内地
	"2402:4e00::/32", // 腾讯云中国内地
	"2407:c080::/32", // 华为云中国内地
	"2409:2000::/21", // 华为软件技术（国内）
	"240c:4000::/22", // 百度云中国内地
	"240f:8000::/24", // AWS 中国北京
	"240f:c000::/24", // 京东云中国内地
}

var cnIPv6Nets []*net.IPNet

func init() {
	cnIPv6Nets = make([]*net.IPNet, 0, len(cnIPv6CIDRs))
	for _, cidr := range cnIPv6CIDRs {
		if _, ipNet, err := net.ParseCIDR(cidr); err == nil {
			cnIPv6Nets = append(cnIPv6Nets, ipNet)
		}
	}
}

func isMainlandChinaIPv6(ip net.IP) bool {
	if ip == nil || ip.To4() != nil {
		return false
	}
	v6 := ip.To16()
	if v6 == nil {
		return false
	}
	for _, n := range cnIPv6Nets {
		if n.Contains(v6) {
			return true
		}
	}
	return false
}

func isMainlandChinaIP(ip net.IP) bool {
	return isMainlandChinaIPv4(ip) || isMainlandChinaIPv6(ip)
}
