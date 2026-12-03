package admin

import (
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// relayForm has the grants for peer relays, like Android's
// PeerRelaysSection.kt (a9dae8cc). A grant that also gives something else is
// shown, but its sides can only be changed in the form of all grants.
func relayForm() form {
	return form{
		section: protocol.AdminPolicyRelays, relays: true, headscale: true,
		fields: []formField{listField("src", true, policy.SlotRelaySrc), listField("dst", true, policy.SlotRelayDst)},
		read: func(m *policy.Model) (out []formItem) {
			for _, r := range m.RelayGrants() {
				// Here this is all that is not in the form, see AdminPolicyItem.Also.
				r.Origin.Extra = r.Also
				out = append(out, formItem{r.Origin, "", [][]string{r.Src, r.Dst}})
			}
			return out
		},
	}
}

// editMixed: Detail is what else is in the grant.
const editMixed policy.EditCode = "mixed"

// relayEdit is for an item that is there and editable. done says that it is
// all of the edit, and path is the item that it makes.
func relayEdit(item *formItem, p *protocol.AdminPolicyEditParams) (edits []policy.Edit, path string, done bool, err error) {
	at := policy.Path(p.Path)
	switch p.Op {
	case protocol.AdminPolicyRemove:
		return []policy.Edit{{Op: policy.EditRemoveRelays, Path: at}}, "", true, nil
	case protocol.AdminPolicySplit:
		parent, index, _ := strings.Cut(strings.TrimPrefix(p.Path, "/"), "/")
		n, err := strconv.Atoi(index)
		if err != nil {
			return nil, "", true, refused(policy.EditNotFound, p.Path)
		}
		return []policy.Edit{{Op: policy.EditSplitRelays, Path: at}}, string(policy.PathOf(parent, n+1)), true, nil
	case protocol.AdminPolicyChangeOp:
		if also := item.origin.Extra; len(also) > 0 {
			return nil, "", true, refused(editMixed, strings.Join(also, ", "))
		}
	}
	return nil, "", false, nil
}

// newRelays has both sides, which were checked before.
func newRelays(p *protocol.AdminPolicyEditParams, sent map[string][]string) ([]policy.Edit, error) {
	fields, err := policy.NewRelayGrant(sent["src"], sent["dst"])
	if err != nil {
		return nil, err
	}
	edit := policy.Edit{Op: policy.EditAddRule, Section: policy.SectionGrants, Fields: fields}
	if p.Comment != nil {
		edit.Comment = *p.Comment
	}
	return []policy.Edit{edit}, nil
}

// pathWarnings are for the question before the save.
func pathWarnings(before, after string) (out []protocol.AdminWarning) {
	relays, derp := policy.PathChanges(before, after)
	if derp {
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnPolicyDERP})
	}
	if relays {
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnPolicyRelays})
	}
	return out
}
