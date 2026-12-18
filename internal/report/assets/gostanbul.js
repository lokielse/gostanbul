// gostanbul report enhancements: filter, sort, uncovered-block navigation.
// Pages are fully usable without this script.
(function () {
  'use strict';

  function cellValue(row, col, numeric) {
    var td = row.cells[col];
    var v = td ? td.getAttribute('data-value') : '';
    if (numeric) {
      var n = parseFloat(v);
      return isFinite(n) ? n : -1;
    }
    return (v || '').toLowerCase();
  }

  function initTable(table) {
    var tbody = table.tBodies[0];
    var headers = table.tHead ? table.tHead.rows[0].cells : [];
    Array.prototype.forEach.call(headers, function (th, col) {
      th.addEventListener('click', function () {
        var desc = th.classList.contains('sorted') && th.classList.contains('asc');
        var numeric = th.getAttribute('data-type') === 'number';
        Array.prototype.forEach.call(headers, function (h) { h.classList.remove('sorted', 'asc', 'desc'); });
        th.classList.add('sorted', desc ? 'desc' : 'asc');
        var rows = Array.prototype.slice.call(tbody.rows);
        rows.sort(function (a, b) {
          var x = cellValue(a, col, numeric), y = cellValue(b, col, numeric);
          var c = x < y ? -1 : x > y ? 1 : 0;
          return desc ? -c : c;
        });
        rows.forEach(function (r) { tbody.appendChild(r); });
      });
    });
  }

  function initFilter(input) {
    input.addEventListener('input', function () {
      var q = input.value.toLowerCase();
      document.querySelectorAll('table.coverage-summary tbody tr').forEach(function (row) {
        var name = row.cells[0] ? row.cells[0].textContent.toLowerCase() : '';
        row.classList.toggle('filtered', name.indexOf(q) < 0);
      });
    });
  }

  // An uncovered region is a maximal run of cline-no/cline-partial rows;
  // cline-neutral rows don't break a run, cline-yes rows do.
  function regions(table) {
    var out = [], cur = null;
    Array.prototype.forEach.call(table.tBodies[0].rows, function (row) {
      var c = row.classList;
      if (c.contains('cline-no') || c.contains('cline-partial')) {
        if (!cur) { cur = []; out.push(cur); }
        cur.push(row);
      } else if (c.contains('cline-yes')) {
        cur = null;
      }
    });
    return out;
  }

  function initSource(table) {
    var regs = regions(table), idx = -1;

    function show(i) {
      document.querySelectorAll('tr.current').forEach(function (r) { r.classList.remove('current'); });
      idx = (i + regs.length) % regs.length;
      var first = regs[idx][0], last = regs[idx][regs[idx].length - 1];
      var on = false;
      Array.prototype.forEach.call(table.tBodies[0].rows, function (row) {
        if (row === first) { on = true; }
        if (on) { row.classList.add('current'); }
        if (row === last) { on = false; }
      });
      first.scrollIntoView({ block: 'center' });
    }

    document.addEventListener('keydown', function (e) {
      if (!regs.length || e.ctrlKey || e.metaKey || e.altKey) { return; }
      var t = e.target.tagName;
      if (t === 'INPUT' || t === 'TEXTAREA') { return; }
      if (e.key === 'n' || e.key === 'j') { show(idx + 1); }
      else if (e.key === 'b' || e.key === 'p' || e.key === 'k') { show(idx < 0 ? regs.length - 1 : idx - 1); }
    });

    function target() {
      document.querySelectorAll('tr.target').forEach(function (r) { r.classList.remove('target'); });
      var id = location.hash.slice(1);
      try { id = decodeURIComponent(id); } catch (e) { /* malformed escape: use raw hash */ }
      var a = id && document.getElementById(id);
      if (a && a.closest) {
        var row = a.closest('tr');
        if (row) {
          row.classList.add('target');
          row.scrollIntoView({ block: 'center' });
        }
      }
    }
    window.addEventListener('hashchange', target);
    target();
  }

  document.querySelectorAll('table.coverage-summary').forEach(initTable);
  var filter = document.getElementById('filter');
  if (filter) { initFilter(filter); }
  var src = document.querySelector('table.source');
  if (src) { initSource(src); }
})();
