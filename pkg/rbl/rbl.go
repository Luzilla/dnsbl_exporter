package rbl

import (
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/Luzilla/dnsbl_exporter/pkg/dns"
	"github.com/Luzilla/godnsbl"
	"log/slog"
)

// answers in this range are errors (e.g. open resolver, rate limit), not listings
var errorRange = net.IPNet{IP: net.IPv4(127, 255, 255, 0), Mask: net.CIDRMask(24, 32)}

// RblResult extends godnsbl and adds RBL name
type Result struct {
	Target    Target
	DomainIPs []string // Distinct answer codes for a listed domain.
	Listed    bool
	Text      string
	Error     bool
	ErrorType error
	Rbl       string
}

// Rbl ... object
type RBL struct {
	Results []Result
	util    *dns.DNSUtil
	logger  *slog.Logger
}

// NewRbl ... factory
func New(util *dns.DNSUtil, logger *slog.Logger) *RBL {
	return &RBL{
		logger:  logger,
		util:    util,
		Results: make([]Result, 0),
	}
}

// Update runs the checks for an IP against against all "rbls"
func (rbl *RBL) Update(target Target, blocklist string, c chan<- Result) {
	go rbl.lookup(blocklist, target, c, rbl.logger.With(
		slog.Group("unit",
			slog.String("target", target.Host),
			slog.String("rbl", blocklist))))
}

func (r *RBL) lookup(blocklist string, target Target, c chan<- Result, logger *slog.Logger) {
	logger.Debug("next up")

	result := Result{
		Target: target,
		Listed: false,
		Rbl:    blocklist,
	}
	domainBased := target.IP == nil

	logger.Debug("about to query RBL")

	var lookup string
	if domainBased {
		lookup = target.Host + "." + result.Rbl
	} else {
		lookup = godnsbl.Reverse(target.IP) + "." + result.Rbl
	}

	logger.Debug("built lookup", slog.String("lookup", lookup))

	res, err := r.util.GetARecords(lookup)
	if err != nil {
		logger.Error("error occurred fetching A record", slog.Any("err", err))

		result.Error = true
		result.ErrorType = err
		c <- result
		return
	}

	if len(res) == 0 {
		// target (domain or ip) is not listed
		c <- result
		return
	}

	if domainBased {
		// DNS answers are unordered and may repeat. Each code needs a unique label set.
		slices.Sort(res)
		res = slices.Compact(res)
	} else {
		// IP-based checks use the first reason for the TXT lookup.
		res = res[:1]
	}

	var reason net.IP
	for i, answer := range res {
		ip := net.ParseIP(answer)
		if ip == nil {
			result.Error = true
			result.ErrorType = fmt.Errorf("invalid RBL answer: %s", answer)
			c <- result
			return
		}
		if errorRange.Contains(ip) {
			result.Error = true
			result.ErrorType = fmt.Errorf("rbl refused the query: %s", ip)
			c <- result
			return
		}
		if i == 0 {
			reason = ip
		}
	}

	logger.Debug("target is listed")
	result.Listed = true
	if domainBased {
		// @see https://datatracker.ietf.org/doc/html/rfc5782
		result.Target.IP = reason
		result.DomainIPs = res
	}

	// fetch (potential) reason
	var txt []string
	if domainBased {
		txt, err = r.util.GetTxtRecords(lookup)
	} else {
		txt, err = r.util.GetTxtRecords(godnsbl.Reverse(reason) + "." + result.Rbl)
	}
	if err != nil {
		logger.Error("error occurred fetching TXT record", slog.Any("err", err))

		result.Error = true
		result.ErrorType = err
		c <- result
		return
	}

	if len(txt) > 0 {
		result.Text = strings.Join(txt, ", ")
	}
	c <- result
}
