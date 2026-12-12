from contracts import VALIDATORS, wire
import json


class Refused(ValueError):
    pass


class Registry:
    def __init__(self, data):
        self.data = data
        self.lookups = []

    def get(self, table, key, definition=None, missing_code="context_not_accessible"):
        self.lookups.append(table + ":" + key)
        value = self.data.get(table, {}).get(key)
        if value is None:
            raise Refused(missing_code)
        if not isinstance(value, dict):
            raise Refused("registry_shape_invalid")
        if definition and not VALIDATORS[definition].is_valid(value):
            raise Refused("registry_shape_invalid")
        return value


def require(ok, code):
    if not ok:
        raise Refused(code)


def native_basis(registry, identity, context, resource):
    if identity["verification"] != "verified":
        return
    basis = registry.get("native_attestations", identity["verification_basis_ref"])
    require(basis.get("context") == context and basis.get("resource_ref") == resource and basis.get("identity") == identity, "native_attestation_invalid")


def historical(registry, request, scene):
    record = registry.get("retained_records", scene["record_ref"], missing_code="record_not_accessible")
    require(record.get("record_ref") == scene["record_ref"] and record.get("project_ref") == request["project_ref"], "record_not_accessible")
    require(VALIDATORS["RetainedRecordContext"].is_valid(record), "registry_shape_invalid")
    require(record["captured_context"]["project_ref"] == record["project_ref"], "record_not_accessible")
    if "asserted_context" in request:
        require(request["asserted_context"] == record["captured_context"], "historical_assertion_mismatch")
    return "historical_eligible"


def live(registry, request, scene, project):
    require(project["state"] == "active", "project_unavailable")
    session = registry.get("sessions", request["research_session_ref"], "ResearchSessionRecord")
    for field in ("project_ref", "target_ref", "execution_context_ref", "research_session_ref"):
        require(session[field] == request[field], "context_not_accessible")
    require(session["context_revision"] == request["context_revision"], "stale_context")
    require(session["state"] == "active", "session_unavailable")
    target = registry.get("targets", request["target_ref"], "TargetRecord")
    execution = registry.get("executions", request["execution_context_ref"], "ExecutionContextRecord")
    require(target["project_ref"] == execution["project_ref"] == request["project_ref"] and target["target_ref"] == execution["target_ref"] == request["target_ref"] and execution["execution_context_ref"] == request["execution_context_ref"], "context_not_accessible")
    require(target["enabled"], "target_disabled")
    require(session["target_revision_snapshot"] == target["target_revision"] and session["execution_revision_snapshot"] == execution["execution_revision"], "context_dependencies_changed")
    artifact = None
    if target["artifact_ref"] is not None:
        artifact = registry.get("artifacts", target["artifact_ref"], "ArtifactDescriptor")
        require(artifact["project_ref"] == request["project_ref"] and artifact["artifact_ref"] == target["artifact_ref"], "context_not_accessible")
    binding = registry.get("bindings", request["provider_binding_ref"], "ProviderBindingRecord")
    for field in ("project_ref", "target_ref", "execution_context_ref", "research_session_ref", "provider_binding_ref"):
        require(binding[field] == request[field], "context_not_accessible")
    require(binding["binding_revision"] == request["binding_revision"], "stale_binding")
    require(binding["state"] == "active", "binding_unavailable")
    resource = registry.get("resources", binding["resource_ref"], "ResourceRecord")
    require(resource["resource_ref"] == binding["resource_ref"] and resource["installation_ref"] == scene["installation_ref"], "resource_not_accessible")
    policy = scene["coordination_policy"]
    require(VALIDATORS["CoordinationPolicy"].is_valid(policy) and policy["installation_ref"] == scene["installation_ref"], "coordination_policy_invalid")
    fallback = policy["unverified_coordination_domain_ref"]
    if resource["native_correspondence"] == "verified":
        basis = registry.get("correspondence_attestations", resource["correspondence_basis_ref"])
        require(basis["resource_ref"] == resource["resource_ref"] and basis["coordination_domain_ref"] == resource["coordination_domain_ref"], "resource_correspondence_invalid")
        require(basis.get("current") is True, "resource_correspondence_stale")
    else:
        require(resource["coordination_domain_ref"] == fallback, "unverified_partition")
    if resource["coordination_domain_ref"] != fallback:
        require(resource["partition_basis_ref"] is not None, "resource_partition_unverified")
        basis = registry.get("partition_attestations", resource["partition_basis_ref"])
        require(basis.get("current") is True and basis.get("installation_ref") == scene["installation_ref"] and basis.get("resource_ref") == resource["resource_ref"] and basis.get("coordination_domain_ref") == resource["coordination_domain_ref"] and basis.get("disjoint_from_unverified_domain_ref") == fallback, "resource_partition_unverified")
    for key, candidate in registry.data.get("resources", {}).items():
        require(isinstance(candidate, dict), "registry_shape_invalid")
        if candidate.get("coordination_domain_ref") == resource["coordination_domain_ref"]:
            r = registry.get("resources", key, "ResourceRecord")
            require(r["resource_ref"] == key and r["installation_ref"] == scene["installation_ref"], "resource_not_accessible")
            require(r["reconciliation_state"] == "clear", "resource_reconciliation_required")
            require(r["active_operation_ref"] is None, "resource_busy")
    require(not scene["policy"]["require_native_exclusive"], "native_exclusivity_unsupported")
    identity = scene["native_identity"]
    require(VALIDATORS["NativeIdentity"].is_valid(identity), "native_identity_shape_invalid")
    native_basis(registry, identity, request, resource["resource_ref"])
    if artifact and artifact["artifact_sha256"] is not None and identity["artifact_sha256"] is not None:
        require(artifact["artifact_sha256"] == identity["artifact_sha256"], "native_identity_mismatch")
    if identity["address_space_ref"] is not None and execution["address_space_ref"] is not None:
        require(identity["address_space_ref"] == execution["address_space_ref"], "native_identity_mismatch")
    if scene["policy"]["require_verified_native"]:
        require(identity["verification"] == "verified", "native_identity_unverified")
        require(scene["native_assessment_current"] is True, "native_identity_not_current")
    elif identity["verification"] != "verified" or scene["native_assessment_current"] is not True:
        require(scene["access"]["allow_unverified_native"] is True, "native_identity_unverified" if identity["verification"] != "verified" else "native_identity_not_current")
    return "context_eligible"


def evaluate(scene):
    registry = Registry(scene["registry"])
    try:
        mode = scene["mode"]
        require(mode in ("live", "historical"), "unsupported_mode")
        request = wire.load(scene.get("request_raw", json.dumps(scene["request"]).encode()))
        require(VALIDATORS["LiveContext" if mode == "live" else "HistoricalAccessContext"].is_valid(request), "request_shape_invalid")
        access = scene["access"]
        require(request["project_ref"] == access["project_ref"] and access["can_read_record" if mode == "historical" else "can_observe"] is True, "access_denied")
        project = registry.get("projects", request["project_ref"], "ProjectRecord")
        require(project["project_ref"] == request["project_ref"] and project["installation_ref"] == scene["installation_ref"], "context_not_accessible")
        code = historical(registry, request, scene) if mode == "historical" else live(registry, request, scene, project)
        return {"eligible": True, "code": code, "lookups": registry.lookups}
    except (Refused, wire.WireError) as e:
        return {"eligible": False, "code": str(e), "lookups": registry.lookups}
