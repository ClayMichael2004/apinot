(function() {
	'use strict';

	try {
		if (sessionStorage.getItem('apinot_privacy_ack') === '1') {
			var bar = document.getElementById('privacy-bar');
			if (bar) bar.classList.add('hidden');
		}
	} catch (err) {}

	function copyWithFallback(text) {
		if (navigator.clipboard && navigator.clipboard.writeText) {
			return navigator.clipboard.writeText(text).catch(function() {
				return legacyCopy(text);
			});
		}
		return legacyCopy(text);
	}

	function legacyCopy(text) {
		return new Promise(function(resolve, reject) {
			try {
				var ta = document.createElement('textarea');
				ta.value = text;
				ta.setAttribute('readonly', '');
				ta.style.position = 'fixed';
				ta.style.opacity = '0';
				document.body.appendChild(ta);
				ta.select();
				var ok = document.execCommand('copy');
				document.body.removeChild(ta);
				if (ok) resolve(); else reject();
			} catch (err) {
				reject(err);
			}
		});
	}

	function setDocsMenuOpen(open) {
		var trigger = document.querySelector('[data-action="toggle-docs-menu"]');
		var menu = document.querySelector('.docs-menu');
		if (!trigger || !menu) return;
		if (open) {
			menu.classList.remove('hidden');
			menu.classList.add('block');
			trigger.setAttribute('aria-expanded', 'true');
			trigger.classList.add('bg-[#1f2229]', 'text-[#4fc3f7]');
		} else {
			menu.classList.add('hidden');
			menu.classList.remove('block');
			trigger.setAttribute('aria-expanded', 'false');
			trigger.classList.remove('bg-[#1f2229]', 'text-[#4fc3f7]');
		}
	}

	document.addEventListener('click', function(e) {
		var docsTrigger = e.target.closest('[data-action="toggle-docs-menu"]');
		if (docsTrigger) {
			e.preventDefault();
			var isOpen = docsTrigger.getAttribute('aria-expanded') === 'true';
			setDocsMenuOpen(!isOpen);
			return;
		}

		if (!e.target.closest('.docs-menu')) {
			setDocsMenuOpen(false);
		}

		var dismissBtn = e.target.closest('[data-action="dismiss-privacy"]');
		if (dismissBtn) {
			var bar = document.getElementById('privacy-bar');
			if (bar) bar.classList.add('hidden');
			try {
				sessionStorage.setItem('apinot_privacy_ack', '1');
			} catch (err) {}
			return;
		}

		var copyBtn = e.target.closest('[data-action="copy-cmd"]');
		if (copyBtn) {
			var text = copyBtn.getAttribute('data-cmd');
			if (!text) return;
			copyWithFallback(text).then(function() {
				var copySvg = copyBtn.querySelector('.copy-svg');
				var checkSvg = copyBtn.querySelector('.check-svg');
				if (copySvg) copySvg.classList.add('hidden');
				if (checkSvg) checkSvg.classList.remove('hidden');
				copyBtn.setAttribute('aria-label', 'Copied');
				var status = document.getElementById('copy-status');
				if (status) {
					status.textContent = 'Copied command to clipboard';
					if (window.__apinotCopyStatusTimer) clearTimeout(window.__apinotCopyStatusTimer);
					window.__apinotCopyStatusTimer = setTimeout(function() {
						status.textContent = '';
					}, 1500);
				}
				setTimeout(function() {
					if (checkSvg) checkSvg.classList.add('hidden');
					if (copySvg) copySvg.classList.remove('hidden');
					copyBtn.setAttribute('aria-label', 'Copy command');
				}, 1500);
			}).catch(function() {});
			return;
		}

		var themeBtn = e.target.closest('[data-action="toggle-theme"]');
		if (themeBtn) {
			var box = themeBtn.closest('.cmd-box');
			var code = box.querySelector('.cmd-code');
			var icons = box.querySelectorAll('.cmd-icon');
			var isLight = box.getAttribute('data-theme') === 'light';
			if (isLight) {
				box.setAttribute('data-theme', 'dark');
				box.classList.remove('bg-white', 'border-gray-300');
				box.classList.add('bg-[#171a21]', 'border-gray-700');
				code.classList.remove('text-[#0f2d52]');
				code.classList.add('text-[#29b6f6]');
				icons.forEach(function(el) {
					el.classList.remove('text-[#171a21]', 'hover:text-[#0f2d52]');
					el.classList.add('text-gray-300', 'hover:text-white');
				});
			} else {
				box.setAttribute('data-theme', 'light');
				box.classList.remove('bg-[#171a21]', 'border-gray-700');
				box.classList.add('bg-white', 'border-gray-300');
				code.classList.remove('text-[#29b6f6]');
				code.classList.add('text-[#0f2d52]');
				icons.forEach(function(el) {
					el.classList.remove('text-gray-300', 'hover:text-white');
					el.classList.add('text-[#171a21]', 'hover:text-[#0f2d52]');
				});
			}
		}
	});

	document.addEventListener('keydown', function(e) {
		var docsTrigger = e.target.closest('[data-action="toggle-docs-menu"]');
		if (docsTrigger && (e.key === 'Enter' || e.key === ' ')) {
			e.preventDefault();
			var isOpen = docsTrigger.getAttribute('aria-expanded') === 'true';
			setDocsMenuOpen(!isOpen);
			return;
		}
		if (e.key === 'Escape') {
			setDocsMenuOpen(false);
		}
	});
})();
