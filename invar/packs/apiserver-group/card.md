# controlplane/apiserver-group

Run bootstrap-group once. Use add-kind with the same domain, group and version to register additional resources. Review the plural, scope, fields and deep copies.

Use one entry directory per group. Apply apiserver-group, component-config, controller and e2e-spec in order. See controlplane/registration for lifecycle constraints.
