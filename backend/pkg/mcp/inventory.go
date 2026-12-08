package mcp

import "encoding/json"

// ApprovedTool is a copied review descriptor, never dispatch or disclosure authority.
type ApprovedTool struct {
	RawName, ModelName, Description, ContractSHA256 string
	ProviderSchema                                  json.RawMessage
}

type ApprovedInventory struct {
	Server, CatalogRevision            string
	DisclosureProfile                  string
	PolicyRevision, InstanceGeneration uint64
	Tools                              []ApprovedTool
}

// ApprovedTools reads current admitted metadata without I/O. Historical, blocked,
// closed or revoked contexts cannot produce a fresh executor inventory.
func (d *Deployment) ApprovedTools(server string, caller WorkspaceCaller) (*ApprovedInventory, error) {
	binding, err := d.workspace(server, caller, false)
	if err != nil {
		return nil, err
	}
	binding.mu.Lock()
	defer binding.mu.Unlock()
	if fault := binding.ownerFaultLocked(caller, false); fault != nil {
		return nil, fault
	}
	catalog, current := binding.client.Catalog()
	if !current || catalog == nil {
		return nil, denyApproval("catalog_not_current")
	}
	binding.authority.mu.Lock()
	defer binding.authority.mu.Unlock()
	if fault := binding.authority.callerFaultLocked(caller.AuthorizationContext); fault != nil {
		return nil, fault
	}
	inventory := &ApprovedInventory{DisclosureProfile: binding.disclosure, Server: catalog.Server, CatalogRevision: catalog.Revision, PolicyRevision: caller.PolicyRevision, InstanceGeneration: binding.identity.Generation, Tools: []ApprovedTool{}}
	for _, tool := range catalog.Tools {
		if binding.authority.toolFaultLocked(caller.AuthorizationContext, catalog.Server, tool.RawName, tool.ContractSHA256) != nil {
			continue
		}
		inventory.Tools = append(inventory.Tools, ApprovedTool{RawName: tool.RawName, ModelName: tool.ModelName, Description: tool.Description, ContractSHA256: tool.ContractSHA256, ProviderSchema: append(json.RawMessage(nil), tool.ProviderSchema...)})
	}
	return inventory, nil
}
