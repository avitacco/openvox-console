# Spec Delta

## ADDED Requirements

### Requirement: A patch run stops when its window closes
The system SHALL check windows before each batch of a patch run that was not
started with an override. Nodes that have become closed SHALL be recorded as
not started, naming the window. Nodes already being patched SHALL be left to
finish.

#### Scenario: The window closes between batches
- **WHEN** a run has patched two of five batches and the window closes
- **THEN** no node of the remaining batches is patched, and each is recorded
  as not started because the window closed

#### Scenario: An overridden run
- **WHEN** a run was started with an override and the window closes
- **THEN** its remaining batches still run
