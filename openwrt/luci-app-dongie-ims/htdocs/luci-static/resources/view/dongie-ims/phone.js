'use strict';
'require view';

/*
 * The standalone page at /dongie.html owns the WebRTC peer connection, the
 * ringtone and the call bar. Keep it in an iframe so it can be popped out
 * unchanged when a live call must survive LuCI navigation.
 */
return view.extend({
	render: function() {
		var sid = (typeof L !== 'undefined' && L.env && L.env.sessionid) ? L.env.sessionid : '';
		var src = '/dongie.html' + (sid ? '#sid=' + encodeURIComponent(sid) : '');
		var frameHeight = 'calc(100vh - 210px)';

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', { 'name': 'content' }, _('Dongie IMS')),

			E('div', { 'class': 'cbi-map-descr' }, [
				_('Calls, SMS and voicemail are served by dongie-ims through the ' +
				  'authenticated CGI shim. A call in progress belongs to this ' +
				  'iframe; use the button to move it to its own tab before ' +
				  'navigating away in LuCI.')
			]),

			E('div', {
				'style': 'display:flex;align-items:center;gap:8px;margin:10px 0'
			}, [
				E('div', { 'style': 'flex:1' }),
				E('a', {
					'class': 'btn cbi-button cbi-button-action',
					'href': src,
					'target': '_blank',
					'rel': 'noopener',
					'style': 'white-space:nowrap'
				}, [_('Pop out in new tab \u2197')])
			]),

			E('iframe', {
				'src': src,
				'title': _('Dongie IMS phone'),
				'allow': 'microphone; autoplay',
				'style': 'width:100%;height:' + frameHeight +
					';min-height:520px;border:1px solid var(--border-color, #ccc);' +
					'border-radius:6px;background:#1e1e2e;display:block'
			})
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
