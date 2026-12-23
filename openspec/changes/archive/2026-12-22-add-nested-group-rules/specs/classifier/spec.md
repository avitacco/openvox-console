# Spec Delta

## ADDED Requirements

### Requirement: Nested match rules
The system SHALL let a group's match rule combine conditions with "all of",
"any of" and "not", nested up to ten levels. A group with no rule and no pins
SHALL still match no node, and a rule containing an empty combination SHALL be
refused.

#### Scenario: A combination inside another
- **WHEN** a rule is "os.family = RedHat and (role = web or role = proxy)"
- **THEN** a RedHat node with role proxy matches, and a RedHat node with role
  db does not

#### Scenario: Negation
- **WHEN** a rule is "os.family = RedHat and not (datacenter = east)"
- **THEN** a RedHat node in datacenter west matches, as does one that reports
  no datacenter

#### Scenario: An empty combination
- **WHEN** a rule containing "not" around an empty list is saved
- **THEN** it is refused, saying which part is empty

#### Scenario: Existing rules
- **WHEN** a console with flat rules is upgraded
- **THEN** every group matches the same nodes as before

### Requirement: Conditions on trusted facts
The system SHALL let a condition match a node's trusted facts, including its
certname and certificate extensions whose names contain dots, and SHALL NOT
let a value a node reports about itself through openvoxserver stand in for
them. The installation guides and the shipped compose stack SHALL restrict
openvoxdb to the certificates of openvoxserver and the console.

#### Scenario: A certname pattern
- **WHEN** a rule is "trusted.certname ~ ^web" and a node named
  web1.example.com has never reported facts
- **THEN** the node matches

#### Scenario: An extension
- **WHEN** a rule compares a certificate extension named by its OID
- **THEN** it matches nodes whose certificate carries that value

#### Scenario: A node reports its own trusted value
- **WHEN** a node submits a custom fact named "trusted"
- **THEN** conditions on trusted facts do not use it

#### Scenario: A node writes to openvoxdb directly
- **WHEN** a node of the shipped compose stack sends facts to openvoxdb with
  its own certificate
- **THEN** openvoxdb refuses them

### Requirement: Flat rules in the API
The system SHALL keep accepting and returning flat rules in their existing
form. It SHALL refuse an update that would replace a nested rule with a flat
one sent by a client that did not state the nested form.

#### Scenario: An existing client
- **WHEN** a client saves a group using the flat fields
- **THEN** it is saved and reads back in the same fields

#### Scenario: An existing client updates a nested group
- **WHEN** that client updates a group whose stored rule is nested
- **THEN** the update is refused as a conflict and the rule is unchanged

### Requirement: Editing nested rules
The console UI SHALL show a nested rule as nested groups of conditions, let a
user add, remove and move them, and preview how many nodes match before
saving.

#### Scenario: Adding a combination
- **WHEN** a user adds an "any of" block with two conditions and saves
- **THEN** the group's rule contains that block

#### Scenario: By keyboard
- **WHEN** a user moves a condition into another block using the keyboard only
- **THEN** the condition moves and its new position is announced
