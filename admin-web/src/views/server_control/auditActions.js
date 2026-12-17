export const auditActions = new Map(Object.entries({
  'peer.access.block':'AccessBlock','peer.access.allow':'AccessAllow',
  'instances.read':'ReadInstances','capabilities.read':'ReadCapabilities','status.read':'ReadHealth',
  'relays.read':'ReadRelays',simulate:'PreviewRoute','config.read':'ReadConfig',
  'config_schema.read':'ReadSchema','config.validate':'ValidateConfig','config.plan':'CreateReviewPlan',
  'config.apply':'ApplyConfigAction','operation.read':'ReadOperation','config_history.read':'ReadHistory',
  'config.rollback':'Rollback','runtime.reload':'ReloadRuntime','audit_events.read':'ReadAudit',
  'logs.sources':'ReadSources','logs.read':'ReadLogs','logs.level.update':'ChangeLogLevel',
}))
