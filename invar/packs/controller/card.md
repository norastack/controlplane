# controlplane/controller

Add one observer per Kind. Fill Reconcile. Keep Group() and the controller arguments inside the two Run registration blocks.

Use one entry directory per group. Apply apiserver-group, component-config, controller and e2e-spec in order. See controlplane/registration for lifecycle constraints.
