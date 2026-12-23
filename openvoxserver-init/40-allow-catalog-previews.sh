#!/bin/sh
# Lets the console compile catalogs for change previews
# (POST /puppet/v4/catalog), which the server's default auth.conf denies
# to everyone.
#
# Off unless CATALOG_PREVIEW_CERTNAME names the certificate the console
# presents to this server ("console" in the install guide). That
# certificate, and no other, can then compile the catalog of ANY node,
# which holds whatever secrets the node's catalog holds.
#
# auth.conf survives a restart but not a recreate, so this runs on every
# boot: it adds the rule, corrects it when the name changed, and takes it
# out again when the setting is gone.
set -e

AUTH_CONF="${CATALOG_PREVIEW_AUTH_CONF:-/etc/puppetlabs/puppetserver/conf.d/auth.conf}"
RUBY="${CATALOG_PREVIEW_RUBY:-/opt/puppetlabs/puppet/bin/ruby}"
RULE_NAME="openvox console catalog previews"

if [ -z "${CATALOG_PREVIEW_CERTNAME:-}" ] && ! grep -q "$RULE_NAME" "$AUTH_CONF"; then
  exit 0
fi

AUTH_CONF="$AUTH_CONF" RULE_NAME="$RULE_NAME" \
ALLOW="${CATALOG_PREVIEW_CERTNAME:-}" "$RUBY" <<'RUBY'
require 'hocon'
require 'hocon/parser/config_document_factory'
require 'hocon/config_value_factory'

auth_conf = ENV.fetch('AUTH_CONF')
name = ENV.fetch('RULE_NAME')
allow = ENV.fetch('ALLOW')

rule = {
  'match-request' => {
    'path'   => '^/puppet/v4/catalog/?$',
    'type'   => 'regex',
    'method' => 'post'
  },
  'allow'      => allow,
  # Before the default rule for the same path (500), which denies
  # everyone: the first rule that matches a request decides it.
  'sort-order' => 400,
  'name'       => name
}

before = Hocon.load(auth_conf)['authorization']['rules']
after = before.reject { |r| r['name'] == name }
after << rule unless allow.empty?
exit 0 if after == before

doc = Hocon::Parser::ConfigDocumentFactory.parse_file(auth_conf)
doc = doc.set_config_value('authorization.rules', Hocon::ConfigValueFactory.from_any_ref(after))
File.write(auth_conf, doc.render)
RUBY
