package fleet

import (
	"context"
	"strings"
	"time"
)

// Site metadata may be incomplete. Never guess the city or ASN from a label.
func regionSite(region string) Site {
	country := strings.ToUpper(strings.TrimSpace(region))
	if !iso.MatchString(country) {
		return Site{}
	}
	for continent, codes := range countryGroups {
		if strings.Contains(" "+codes+" ", " "+country+" ") {
			return Site{Country: country, Continent: continent}
		}
	}
	return Site{}
}

// Initialize a managed pool only after a successful lease and activation.
// A custom policy (including a legacy catch-all) always wins. Validate before
// taking the transaction lock, then recheck drafts which do not bump revision.
func (h Hub) EnsureDefaultRoute(ctx context.Context, a GeoAgent) error {
	var c Center
	if err := h.DB.First(&c, "id = ?", h.CenterID).Error; err != nil {
		return err
	}
	if c.Routing != nil || c.Draft != nil || len(c.Geo) != 0 || c.Revision == 0 || c.Revision != c.SyncedRevision || c.SyncError != "" {
		return nil
	}
	var nodes []Node
	if err := h.DB.Select("id,region").Where("center_id = ? AND state = ?", h.CenterID, "active").Find(&nodes).Error; err != nil {
		return err
	}
	if len(nodes) == 0 {
		return nil
	}
	auto := Routing{Sites: map[string]Site{}, Policy: Policy{Providers: []Network{}, Forbid: []Forbidden{}, Rules: []DirectedRule{}, Default: "auto_static"}}
	for _, node := range nodes {
		auto.Sites[node.ID] = regionSite(node.Region)
	}
	input, err := h.prepare(ctx, a, c.Revision, &auto)
	if err != nil {
		return err
	}
	check, err := a.ValidateV2(ctx, *input.Draft)
	if err != nil {
		return err
	}
	if !check.Valid || check.CenterID != h.CenterID || check.BaseRevision != input.ExpectedRevision {
		return ErrConflict
	}
	return h.update(time.Now().UTC(), 0, &c.Revision, func(ch *change) error {
		if ch.running() || ch.Routing != nil || ch.Draft != nil || len(ch.Geo) > 0 {
			return ErrConflict
		}
		ch.Routing = &auto
		return ch.event("", "route_default", "automatic two-end routing enabled", false)
	})
}

// Same ISO groups as the dashboard region picker.
var countryGroups = map[string]string{
	"AS": "AF AE AM AZ BD BH BN BT CN CY GE HK ID IL IN IO IQ IR JO JP KG KH KP KR KW KZ LA LB LK MM MN MO MV MY NP OM PH PK PS QA SA SG SY TH TJ TL TM TR TW UZ VN YE",
	"EU": "AD AL AT AX BA BE BG BY CH CZ DE DK EE ES FI FO FR GB GG GI GR HR HU IE IM IS IT JE LI LT LU LV MC MD ME MK MT NL NO PL PT RO RS RU SE SI SJ SK SM UA VA",
	"NA": "AG AI AW BB BL BM BQ BS BZ CA CR CU CW DM DO GD GL GP GT HN HT JM KN KY LC MF MQ MS MX NI PA PM PR SV SX TC TT US VC VG VI",
	"SA": "AR BO BR CL CO EC FK GF GY PE PY SR UY VE",
	"AF": "AO BF BI BJ BW CD CF CG CI CM CV DJ DZ EG EH ER ET GA GH GM GN GQ GW KE KM LR LS LY MA MG ML MR MU MW MZ NA NE NG RE RW SC SD SH SL SN SO SS ST SZ TD TG TN TZ UG YT ZA ZM ZW",
	"OC": "AS AU CC CK CX FJ FM GU KI MH MP NC NF NR NU NZ PF PG PN PW SB TK TO TV UM VU WF WS",
	"AN": "AQ BV GS HM TF",
}
