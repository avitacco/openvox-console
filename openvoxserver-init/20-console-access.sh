#!/bin/sh
# Lets the console use openvoxserver, and owns every rule in its auth.conf
# that does so. The stock rules refuse the console all of these:
#
#   - clearing the environment cache, without which deployed code does not
#     reach nodes until the server restarts. OpenVox Server 9 allows it
#     only to certificates with the pp_cli_auth extension.
#   - reading each environment's classes, which fills the class picker on
#     a node group's page.
#   - compiling catalogs for change previews. Off unless
#     CATALOG_PREVIEW_CERTNAME names a certificate: whoever holds its key
#     can then compile the catalog of ANY node, secrets included.
#
# The first two go to the console's own certificate, the one it presents
# to this server: CONSOLE_CERTNAME, else CLASS_DISCOVERY_CERTNAME (the
# older name of the setting), else "console".
#
# auth.conf survives a restart but not a recreate, so this runs on every
# boot. It replaces every rule named "openvox console ...", whichever
# version wrote it, and leaves the file alone when nothing would change.
#
# It never fails the boot. A server that starts without these rules still
# serves its nodes, and the console reports what it is refused.
#
# Overridable, for tests: CONSOLE_ACCESS_AUTH_CONF, CONSOLE_ACCESS_RUBY.

AUTH_CONF="${CONSOLE_ACCESS_AUTH_CONF:-/etc/puppetlabs/puppetserver/conf.d/auth.conf}"
RUBY="${CONSOLE_ACCESS_RUBY:-/opt/puppetlabs/puppet/bin/ruby}"

AUTH_CONF="$AUTH_CONF" \
CONSOLE="${CONSOLE_CERTNAME:-${CLASS_DISCOVERY_CERTNAME:-console}}" \
PREVIEWS="${CATALOG_PREVIEW_CERTNAME:-}" "$RUBY" <<'RUBY'
require 'tempfile'

PREFIX = 'openvox console '

def rule(name, path, type, method, allow, order)
  {
    'match-request' => { 'path' => path, 'type' => type, 'method' => method },
    'allow'         => allow,
    'sort-order'    => order,
    'name'          => PREFIX + name
  }
end

def replace(path, content)
  # A rename would replace a file this user may not write.
  raise Errno::EACCES, path unless File.writable?(path)

  temp = Tempfile.create('auth.conf.', File.dirname(path))
  begin
    temp.write(content)
    temp.close
    File.chmod(File.stat(path).mode & 0o7777, temp.path)
    File.rename(temp.path, path)
  rescue Errno::EBUSY
    # The file is itself a mount, which cannot be renamed over.
    File.write(path, content)
  ensure
    File.unlink(temp.path) if File.exist?(temp.path)
  end
end

auth_conf = ENV.fetch('AUTH_CONF')
console = ENV.fetch('CONSOLE')
previews = ENV.fetch('PREVIEWS')

begin
  require 'hocon'
  require 'hocon/parser/config_document_factory'
  require 'hocon/config_value_factory'

  # The first rule that matches a request decides it. 400 comes before the
  # stock rule for the same path (500), so a rule here must also repeat
  # what that one allows and should keep allowing.
  wanted = [
    rule('environment cache', '/puppet-admin-api/v1/environment-cache', 'path', 'delete',
         [console, { 'extensions' => { 'pp_cli_auth' => 'true' } }], 400),
    rule('class discovery', '/puppet/v3/environment_classes', 'path', 'get', console, 500)
  ]
  wanted << rule('catalog previews', '^/puppet/v4/catalog/?$', 'regex', 'post', previews, 400) unless previews.empty?

  before = Hocon.load(auth_conf)['authorization']['rules']
  after = before.reject { |r| r['name'].to_s.start_with?(PREFIX) } + wanted
  if after != before
    doc = Hocon::Parser::ConfigDocumentFactory.parse_file(auth_conf)
    doc = doc.set_config_value('authorization.rules', Hocon::ConfigValueFactory.from_any_ref(after))
    replace(auth_conf, doc.render)
    puts "console-access: #{auth_conf} now lets #{console} clear the environment cache and read classes"
  end
rescue StandardError, LoadError => e
  puts "console-access: ERROR: could not give the console its access in #{auth_conf}: #{e.message}"
  puts 'console-access: deployed code will not reach nodes until this server restarts'
end
RUBY
[ $? -eq 0 ] || echo "console-access: ERROR: could not run $RUBY, so $AUTH_CONF was not changed; deployed code will not reach nodes until this server restarts"
exit 0
