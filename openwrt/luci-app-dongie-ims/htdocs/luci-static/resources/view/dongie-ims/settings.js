'use strict';
'require view';
'require form';
'require uci';
'require fs';
'require ui';

function validCIDR(value) {
	if (value == null || value === '')
		return true;
	if (!/^[0-9A-Fa-f:.]+\/[0-9]{1,3}$/.test(value))
		return _('Enter an IPv4 or IPv6 CIDR, e.g. 192.168.4.0/24');
	return true;
}

return view.extend({
	render: function() {
		var m, s, o;

		m = new form.Map('dongie-ims', _('Dongie IMS'),
			_('Configures the dongie-ims daemon. Changes restart the service; ' +
			  'a call in progress is dropped. The Phone tab keeps its own ' +
			  'WebRTC session.'));

		/* ------------------------------------------------------------ */
		/* General, IMS, VoLTE and allowlists                           */
		/* ------------------------------------------------------------ */

		s = m.section(form.NamedSection, 'main', 'dongie_ims', _('General'));
		s.anonymous = true;
		s.addremove = false;

		o = s.option(form.Flag, 'enabled', _('Enable service'));
		o.default = '0';
		o.rmempty = false;
		o.description = _('Start dongie-ims at boot and keep it running under procd.');

		o = s.option(form.ListValue, 'mode', _('Access mode'));
		o.value('vowifi', _('VoWiFi only'));
		o.value('volte', _('VoLTE only'));
		o.value('volte+vowifi', _('VoLTE, VoWiFi as fallback'));
		o.value('vowifi+volte', _('VoWiFi, VoLTE as fallback'));
		o.default = 'vowifi';
		o.rmempty = false;

		o = s.option(form.ListValue, 'on_call', _('Incoming calls'));
		o.value('ring', _('Ring (let the network decide)'));
		o.value('reject', _('Reject with 486 Busy'));
		o.default = 'ring';
		o.rmempty = false;

		o = s.option(form.ListValue, 'log_level', _('Log level'));
		o.value('debug', _('Debug'));
		o.value('info', _('Info'));
		o.value('warn', _('Warning'));
		o.value('error', _('Error'));
		o.default = 'info';
		o.rmempty = false;

		o = s.option(form.Value, 'qmi', _('QMI device'));
		o.default = '/dev/wwan0qmi0';
		o.placeholder = '/dev/wwan0qmi0';
		o.rmempty = false;
		o.description = _('Modem QMI port opened through qmi-proxy for SIM access.');

		o = s.option(form.Value, 'imei', _('Terminal IMEI'));
		o.placeholder = _('automatic (ModemManager)');
		o.description = _('Leave empty to query ModemManager.');
		o.validate = function(section_id, value) {
			if (value == null || value === '')
				return true;
			if (!/^[0-9]{14,16}$/.test(value))
				return _('Enter 14-16 digits, or leave empty');
			return true;
		};

		o = s.option(form.Value, 'volte_iface', _('VoLTE interface'));
		o.default = 'wwan1';
		o.placeholder = 'wwan1';
		o.description = _('bam-dmux interface used for the IMS PDN. The daemon ' +
			'currently expects wwan1; change only with a matching build.');

		o = s.option(form.Value, 'volte_mux_id', _('VoLTE mux channel'));
		o.default = '1';
		o.placeholder = '1';
		o.datatype = 'uinteger';
		o.description = _('bam-dmux channel that carries DATA6_CNTL.');

		o = s.option(form.ListValue, 'volte_pdn_type', _('VoLTE PDN type'));
		o.value('ipv4v6', _('IPv4/IPv6 (dual stack, fall back to what the network allows)'));
		o.value('ipv4', _('IPv4 only'));
		o.value('ipv6', _('IPv6 only'));
		o.default = 'ipv4v6';
		o.rmempty = false;

		o = s.option(form.DynamicList, 'bridge_allow', _('WebRTC media allowlist'));
		o.validate = validCIDR;
		o.description = _('CIDR networks allowed to reach the browser audio ' +
			'bridge on UDP 40100-40199. dongie-ims also has its own compiled-in ' +
			'filter; keep both lists in sync.');

		o = s.option(form.DynamicList, 'sip_allow', _('SIP allowlist'));
		o.validate = validCIDR;
		o.description = _('CIDR networks allowed to reach the SIP registrar. ' +
			'Matches the daemon\'s compiled-in SIP peer filter.');

		/* ------------------------------------------------------------ */
		/* Voicemail                                                    */
		/* ------------------------------------------------------------ */

		s = m.section(form.NamedSection, 'voicemail', 'voicemail', _('Voicemail'));
		s.anonymous = true;
		s.addremove = false;

		o = s.option(form.ListValue, 'mode', _('Answering mode'));
		o.value('off', _('Off'));
		o.value('delay', _('After a delay'));
		o.value('now', _('Immediately'));
		o.default = 'off';
		o.rmempty = false;

		o = s.option(form.Value, 'delay_secs', _('Ring delay (seconds)'));
		o.datatype = 'range(1,120)';
		o.default = '20';
		o.depends('mode', 'delay');

		o = s.option(form.ListValue, 'greeting', _('Greeting'));
		o.value('none', _('None'));
		o.value('beep', _('Beep'));
		o.value('modem', _('Dial-up modem handshake'));
		o.value('fax', _('Fax handshake'));
		o.value('file', _('Uploaded WAV (/etc/dongie-ims/ims-greeting.wav)'));
		o.default = 'beep';
		o.rmempty = false;

		o = s.option(form.Value, 'max_secs', _('Maximum recording (seconds)'));
		o.datatype = 'range(10,300)';
		o.default = '120';
		o.rmempty = false;

		o = s.option(form.Flag, 'persist', _('Store recordings on flash'));
		o.default = '0';
		o.rmempty = false;
		o.description = _('Off keeps up to 30 recordings / 20 MB in RAM until reboot.');

		o = s.option(form.Flag, 'unknown_only', _('Only take calls from unknown numbers'));
		o.default = '0';
		o.rmempty = false;

		/* ------------------------------------------------------------ */
		/* SIP phone apps                                               */
		/* ------------------------------------------------------------ */

		s = m.section(form.NamedSection, 'sip', 'sip', _('SIP phone apps'));
		s.anonymous = true;
		s.addremove = false;

		o = s.option(form.Flag, 'enabled', _('Enable SIP registrar'));
		o.default = '0';
		o.rmempty = false;
		o.description = _('UDP and TCP SIP with digest login. Accounts are read ' +
			'from /etc/dongie-ims/ims-sip.json and are not managed here.');

		o = s.option(form.Value, 'port', _('SIP port'));
		o.datatype = 'range(1024,65535)';
		o.default = '5060';
		o.placeholder = '5060';
		o.rmempty = false;

		/* ------------------------------------------------------------ */
		/* Apply                                                        */
		/* ------------------------------------------------------------ */

		this.handleSaveApply = function(ev, mode) {
			return this.handleSave(ev).then(function() {
				return uci.apply();
			}).catch(function(err) {
				if (String(err).indexOf('No data') === -1)
					throw err;
			}).then(function() {
				return new Promise(function(resolve) {
					window.setTimeout(resolve, 2000);
				});
			}).then(function() {
				return L.resolveDefault(uci.callConfirm(), null);
			}).then(function() {
				return fs.exec('/etc/init.d/dongie-ims', ['reload']);
			}).catch(function(err) {
				ui.addNotification(null,
					E('p', _('Saved, but restarting dongie-ims failed: ') + (err || '')),
					'danger');
			});
		};

		return m.render();
	}
});
