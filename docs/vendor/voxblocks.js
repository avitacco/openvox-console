/**
 * @license
 * Copyright 2019 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const dt = globalThis, Wt = dt.ShadowRoot && (dt.ShadyCSS === void 0 || dt.ShadyCSS.nativeShadow) && "adoptedStyleSheets" in Document.prototype && "replace" in CSSStyleSheet.prototype, Xt = Symbol(), xo = /* @__PURE__ */ new WeakMap();
let Po = class {
  constructor(e, r, s) {
    if (this._$cssResult$ = !0, s !== Xt) throw Error("CSSResult is not constructable. Use `unsafeCSS` or `css` instead.");
    this.cssText = e, this.t = r;
  }
  get styleSheet() {
    let e = this.o;
    const r = this.t;
    if (Wt && e === void 0) {
      const s = r !== void 0 && r.length === 1;
      s && (e = xo.get(r)), e === void 0 && ((this.o = e = new CSSStyleSheet()).replaceSync(this.cssText), s && xo.set(r, e));
    }
    return e;
  }
  toString() {
    return this.cssText;
  }
};
const Jo = (t) => new Po(typeof t == "string" ? t : t + "", void 0, Xt), d = (t, ...e) => {
  const r = t.length === 1 ? t[0] : e.reduce((s, o, i) => s + ((a) => {
    if (a._$cssResult$ === !0) return a.cssText;
    if (typeof a == "number") return a;
    throw Error("Value passed to 'css' function must be a 'css' function result: " + a + ". Use 'unsafeCSS' to pass non-literal values, but take care to ensure page security.");
  })(o) + t[i + 1], t[0]);
  return new Po(r, t, Xt);
}, Qo = (t, e) => {
  if (Wt) t.adoptedStyleSheets = e.map((r) => r instanceof CSSStyleSheet ? r : r.styleSheet);
  else for (const r of e) {
    const s = document.createElement("style"), o = dt.litNonce;
    o !== void 0 && s.setAttribute("nonce", o), s.textContent = r.cssText, t.appendChild(s);
  }
}, fo = Wt ? (t) => t : (t) => t instanceof CSSStyleSheet ? ((e) => {
  let r = "";
  for (const s of e.cssRules) r += s.cssText;
  return Jo(r);
})(t) : t;
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const { is: er, defineProperty: tr, getOwnPropertyDescriptor: or, getOwnPropertyNames: rr, getOwnPropertySymbols: sr, getPrototypeOf: ir } = Object, R = globalThis, go = R.trustedTypes, ar = go ? go.emptyScript : "", Dt = R.reactiveElementPolyfillSupport, Ve = (t, e) => t, ht = { toAttribute(t, e) {
  switch (e) {
    case Boolean:
      t = t ? ar : null;
      break;
    case Object:
    case Array:
      t = t == null ? t : JSON.stringify(t);
  }
  return t;
}, fromAttribute(t, e) {
  let r = t;
  switch (e) {
    case Boolean:
      r = t !== null;
      break;
    case Number:
      r = t === null ? null : Number(t);
      break;
    case Object:
    case Array:
      try {
        r = JSON.parse(t);
      } catch {
        r = null;
      }
  }
  return r;
} }, Gt = (t, e) => !er(t, e), bo = { attribute: !0, type: String, converter: ht, reflect: !1, useDefault: !1, hasChanged: Gt };
Symbol.metadata ?? (Symbol.metadata = Symbol("metadata")), R.litPropertyMetadata ?? (R.litPropertyMetadata = /* @__PURE__ */ new WeakMap());
let me = class extends HTMLElement {
  static addInitializer(e) {
    this._$Ei(), (this.l ?? (this.l = [])).push(e);
  }
  static get observedAttributes() {
    return this.finalize(), this._$Eh && [...this._$Eh.keys()];
  }
  static createProperty(e, r = bo) {
    if (r.state && (r.attribute = !1), this._$Ei(), this.prototype.hasOwnProperty(e) && ((r = Object.create(r)).wrapped = !0), this.elementProperties.set(e, r), !r.noAccessor) {
      const s = Symbol(), o = this.getPropertyDescriptor(e, s, r);
      o !== void 0 && tr(this.prototype, e, o);
    }
  }
  static getPropertyDescriptor(e, r, s) {
    const { get: o, set: i } = or(this.prototype, e) ?? { get() {
      return this[r];
    }, set(a) {
      this[r] = a;
    } };
    return { get: o, set(a) {
      const p = o == null ? void 0 : o.call(this);
      i == null || i.call(this, a), this.requestUpdate(e, p, s);
    }, configurable: !0, enumerable: !0 };
  }
  static getPropertyOptions(e) {
    return this.elementProperties.get(e) ?? bo;
  }
  static _$Ei() {
    if (this.hasOwnProperty(Ve("elementProperties"))) return;
    const e = ir(this);
    e.finalize(), e.l !== void 0 && (this.l = [...e.l]), this.elementProperties = new Map(e.elementProperties);
  }
  static finalize() {
    if (this.hasOwnProperty(Ve("finalized"))) return;
    if (this.finalized = !0, this._$Ei(), this.hasOwnProperty(Ve("properties"))) {
      const r = this.properties, s = [...rr(r), ...sr(r)];
      for (const o of s) this.createProperty(o, r[o]);
    }
    const e = this[Symbol.metadata];
    if (e !== null) {
      const r = litPropertyMetadata.get(e);
      if (r !== void 0) for (const [s, o] of r) this.elementProperties.set(s, o);
    }
    this._$Eh = /* @__PURE__ */ new Map();
    for (const [r, s] of this.elementProperties) {
      const o = this._$Eu(r, s);
      o !== void 0 && this._$Eh.set(o, r);
    }
    this.elementStyles = this.finalizeStyles(this.styles);
  }
  static finalizeStyles(e) {
    const r = [];
    if (Array.isArray(e)) {
      const s = new Set(e.flat(1 / 0).reverse());
      for (const o of s) r.unshift(fo(o));
    } else e !== void 0 && r.push(fo(e));
    return r;
  }
  static _$Eu(e, r) {
    const s = r.attribute;
    return s === !1 ? void 0 : typeof s == "string" ? s : typeof e == "string" ? e.toLowerCase() : void 0;
  }
  constructor() {
    super(), this._$Ep = void 0, this.isUpdatePending = !1, this.hasUpdated = !1, this._$Em = null, this._$Ev();
  }
  _$Ev() {
    var e;
    this._$ES = new Promise((r) => this.enableUpdating = r), this._$AL = /* @__PURE__ */ new Map(), this._$E_(), this.requestUpdate(), (e = this.constructor.l) == null || e.forEach((r) => r(this));
  }
  addController(e) {
    var r;
    (this._$EO ?? (this._$EO = /* @__PURE__ */ new Set())).add(e), this.renderRoot !== void 0 && this.isConnected && ((r = e.hostConnected) == null || r.call(e));
  }
  removeController(e) {
    var r;
    (r = this._$EO) == null || r.delete(e);
  }
  _$E_() {
    const e = /* @__PURE__ */ new Map(), r = this.constructor.elementProperties;
    for (const s of r.keys()) this.hasOwnProperty(s) && (e.set(s, this[s]), delete this[s]);
    e.size > 0 && (this._$Ep = e);
  }
  createRenderRoot() {
    const e = this.shadowRoot ?? this.attachShadow(this.constructor.shadowRootOptions);
    return Qo(e, this.constructor.elementStyles), e;
  }
  connectedCallback() {
    var e;
    this.renderRoot ?? (this.renderRoot = this.createRenderRoot()), this.enableUpdating(!0), (e = this._$EO) == null || e.forEach((r) => {
      var s;
      return (s = r.hostConnected) == null ? void 0 : s.call(r);
    });
  }
  enableUpdating(e) {
  }
  disconnectedCallback() {
    var e;
    (e = this._$EO) == null || e.forEach((r) => {
      var s;
      return (s = r.hostDisconnected) == null ? void 0 : s.call(r);
    });
  }
  attributeChangedCallback(e, r, s) {
    this._$AK(e, s);
  }
  _$ET(e, r) {
    var i;
    const s = this.constructor.elementProperties.get(e), o = this.constructor._$Eu(e, s);
    if (o !== void 0 && s.reflect === !0) {
      const a = (((i = s.converter) == null ? void 0 : i.toAttribute) !== void 0 ? s.converter : ht).toAttribute(r, s.type);
      this._$Em = e, a == null ? this.removeAttribute(o) : this.setAttribute(o, a), this._$Em = null;
    }
  }
  _$AK(e, r) {
    var i, a;
    const s = this.constructor, o = s._$Eh.get(e);
    if (o !== void 0 && this._$Em !== o) {
      const p = s.getPropertyOptions(o), x = typeof p.converter == "function" ? { fromAttribute: p.converter } : ((i = p.converter) == null ? void 0 : i.fromAttribute) !== void 0 ? p.converter : ht;
      this._$Em = o;
      const g = x.fromAttribute(r, p.type);
      this[o] = g ?? ((a = this._$Ej) == null ? void 0 : a.get(o)) ?? g, this._$Em = null;
    }
  }
  requestUpdate(e, r, s, o = !1, i) {
    var a;
    if (e !== void 0) {
      const p = this.constructor;
      if (o === !1 && (i = this[e]), s ?? (s = p.getPropertyOptions(e)), !((s.hasChanged ?? Gt)(i, r) || s.useDefault && s.reflect && i === ((a = this._$Ej) == null ? void 0 : a.get(e)) && !this.hasAttribute(p._$Eu(e, s)))) return;
      this.C(e, r, s);
    }
    this.isUpdatePending === !1 && (this._$ES = this._$EP());
  }
  C(e, r, { useDefault: s, reflect: o, wrapped: i }, a) {
    s && !(this._$Ej ?? (this._$Ej = /* @__PURE__ */ new Map())).has(e) && (this._$Ej.set(e, a ?? r ?? this[e]), i !== !0 || a !== void 0) || (this._$AL.has(e) || (this.hasUpdated || s || (r = void 0), this._$AL.set(e, r)), o === !0 && this._$Em !== e && (this._$Eq ?? (this._$Eq = /* @__PURE__ */ new Set())).add(e));
  }
  async _$EP() {
    this.isUpdatePending = !0;
    try {
      await this._$ES;
    } catch (r) {
      Promise.reject(r);
    }
    const e = this.scheduleUpdate();
    return e != null && await e, !this.isUpdatePending;
  }
  scheduleUpdate() {
    return this.performUpdate();
  }
  performUpdate() {
    var s;
    if (!this.isUpdatePending) return;
    if (!this.hasUpdated) {
      if (this.renderRoot ?? (this.renderRoot = this.createRenderRoot()), this._$Ep) {
        for (const [i, a] of this._$Ep) this[i] = a;
        this._$Ep = void 0;
      }
      const o = this.constructor.elementProperties;
      if (o.size > 0) for (const [i, a] of o) {
        const { wrapped: p } = a, x = this[i];
        p !== !0 || this._$AL.has(i) || x === void 0 || this.C(i, void 0, a, x);
      }
    }
    let e = !1;
    const r = this._$AL;
    try {
      e = this.shouldUpdate(r), e ? (this.willUpdate(r), (s = this._$EO) == null || s.forEach((o) => {
        var i;
        return (i = o.hostUpdate) == null ? void 0 : i.call(o);
      }), this.update(r)) : this._$EM();
    } catch (o) {
      throw e = !1, this._$EM(), o;
    }
    e && this._$AE(r);
  }
  willUpdate(e) {
  }
  _$AE(e) {
    var r;
    (r = this._$EO) == null || r.forEach((s) => {
      var o;
      return (o = s.hostUpdated) == null ? void 0 : o.call(s);
    }), this.hasUpdated || (this.hasUpdated = !0, this.firstUpdated(e)), this.updated(e);
  }
  _$EM() {
    this._$AL = /* @__PURE__ */ new Map(), this.isUpdatePending = !1;
  }
  get updateComplete() {
    return this.getUpdateComplete();
  }
  getUpdateComplete() {
    return this._$ES;
  }
  shouldUpdate(e) {
    return !0;
  }
  update(e) {
    this._$Eq && (this._$Eq = this._$Eq.forEach((r) => this._$ET(r, this[r]))), this._$EM();
  }
  updated(e) {
  }
  firstUpdated(e) {
  }
};
me.elementStyles = [], me.shadowRootOptions = { mode: "open" }, me[Ve("elementProperties")] = /* @__PURE__ */ new Map(), me[Ve("finalized")] = /* @__PURE__ */ new Map(), Dt == null || Dt({ ReactiveElement: me }), (R.reactiveElementVersions ?? (R.reactiveElementVersions = [])).push("2.1.2");
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const De = globalThis, mo = (t) => t, pt = De.trustedTypes, yo = pt ? pt.createPolicy("lit-html", { createHTML: (t) => t }) : void 0, Eo = "$lit$", I = `lit$${Math.random().toFixed(9).slice(2)}$`, So = "?" + I, nr = `<${So}>`, oe = document, Te = () => oe.createComment(""), He = (t) => t === null || typeof t != "object" && typeof t != "function", Yt = Array.isArray, lr = (t) => Yt(t) || typeof (t == null ? void 0 : t[Symbol.iterator]) == "function", Tt = `[ 	
\f\r]`, je = /<(?:(!--|\/[^a-zA-Z])|(\/?[a-zA-Z][^>\s]*)|(\/?$))/g, wo = /-->/g, $o = />/g, J = RegExp(`>|${Tt}(?:([^\\s"'>=/]+)(${Tt}*=${Tt}*(?:[^ 	
\f\r"'\`<>=]|("|')|))|$)`, "g"), _o = /'/g, Co = /"/g, zo = /^(?:script|style|textarea|title)$/i, jo = (t) => (e, ...r) => ({ _$litType$: t, strings: e, values: r }), l = jo(1), c = jo(2), L = Symbol.for("lit-noChange"), v = Symbol.for("lit-nothing"), ko = /* @__PURE__ */ new WeakMap(), ee = oe.createTreeWalker(oe, 129);
function Vo(t, e) {
  if (!Yt(t) || !t.hasOwnProperty("raw")) throw Error("invalid template strings array");
  return yo !== void 0 ? yo.createHTML(e) : e;
}
const cr = (t, e) => {
  const r = t.length - 1, s = [];
  let o, i = e === 2 ? "<svg>" : e === 3 ? "<math>" : "", a = je;
  for (let p = 0; p < r; p++) {
    const x = t[p];
    let g, m, b = -1, j = 0;
    for (; j < x.length && (a.lastIndex = j, m = a.exec(x), m !== null); ) j = a.lastIndex, a === je ? m[1] === "!--" ? a = wo : m[1] !== void 0 ? a = $o : m[2] !== void 0 ? (zo.test(m[2]) && (o = RegExp("</" + m[2], "g")), a = J) : m[3] !== void 0 && (a = J) : a === J ? m[0] === ">" ? (a = o ?? je, b = -1) : m[1] === void 0 ? b = -2 : (b = a.lastIndex - m[2].length, g = m[1], a = m[3] === void 0 ? J : m[3] === '"' ? Co : _o) : a === Co || a === _o ? a = J : a === wo || a === $o ? a = je : (a = J, o = void 0);
    const H = a === J && t[p + 1].startsWith("/>") ? " " : "";
    i += a === je ? x + nr : b >= 0 ? (s.push(g), x.slice(0, b) + Eo + x.slice(b) + I + H) : x + I + (b === -2 ? p : H);
  }
  return [Vo(t, i + (t[r] || "<?>") + (e === 2 ? "</svg>" : e === 3 ? "</math>" : "")), s];
};
class Ie {
  constructor({ strings: e, _$litType$: r }, s) {
    let o;
    this.parts = [];
    let i = 0, a = 0;
    const p = e.length - 1, x = this.parts, [g, m] = cr(e, r);
    if (this.el = Ie.createElement(g, s), ee.currentNode = this.el.content, r === 2 || r === 3) {
      const b = this.el.content.firstChild;
      b.replaceWith(...b.childNodes);
    }
    for (; (o = ee.nextNode()) !== null && x.length < p; ) {
      if (o.nodeType === 1) {
        if (o.hasAttributes()) for (const b of o.getAttributeNames()) if (b.endsWith(Eo)) {
          const j = m[a++], H = o.getAttribute(b).split(I), lt = /([.?@])?(.*)/.exec(j);
          x.push({ type: 1, index: i, name: lt[2], strings: H, ctor: lt[1] === "." ? hr : lt[1] === "?" ? pr : lt[1] === "@" ? vr : kt }), o.removeAttribute(b);
        } else b.startsWith(I) && (x.push({ type: 6, index: i }), o.removeAttribute(b));
        if (zo.test(o.tagName)) {
          const b = o.textContent.split(I), j = b.length - 1;
          if (j > 0) {
            o.textContent = pt ? pt.emptyScript : "";
            for (let H = 0; H < j; H++) o.append(b[H], Te()), ee.nextNode(), x.push({ type: 2, index: ++i });
            o.append(b[j], Te());
          }
        }
      } else if (o.nodeType === 8) if (o.data === So) x.push({ type: 2, index: i });
      else {
        let b = -1;
        for (; (b = o.data.indexOf(I, b + 1)) !== -1; ) x.push({ type: 7, index: i }), b += I.length - 1;
      }
      i++;
    }
  }
  static createElement(e, r) {
    const s = oe.createElement("template");
    return s.innerHTML = e, s;
  }
}
function ye(t, e, r = t, s) {
  var a, p;
  if (e === L) return e;
  let o = s !== void 0 ? (a = r._$Co) == null ? void 0 : a[s] : r._$Cl;
  const i = He(e) ? void 0 : e._$litDirective$;
  return (o == null ? void 0 : o.constructor) !== i && ((p = o == null ? void 0 : o._$AO) == null || p.call(o, !1), i === void 0 ? o = void 0 : (o = new i(t), o._$AT(t, r, s)), s !== void 0 ? (r._$Co ?? (r._$Co = []))[s] = o : r._$Cl = o), o !== void 0 && (e = ye(t, o._$AS(t, e.values), o, s)), e;
}
class dr {
  constructor(e, r) {
    this._$AV = [], this._$AN = void 0, this._$AD = e, this._$AM = r;
  }
  get parentNode() {
    return this._$AM.parentNode;
  }
  get _$AU() {
    return this._$AM._$AU;
  }
  u(e) {
    const { el: { content: r }, parts: s } = this._$AD, o = ((e == null ? void 0 : e.creationScope) ?? oe).importNode(r, !0);
    ee.currentNode = o;
    let i = ee.nextNode(), a = 0, p = 0, x = s[0];
    for (; x !== void 0; ) {
      if (a === x.index) {
        let g;
        x.type === 2 ? g = new tt(i, i.nextSibling, this, e) : x.type === 1 ? g = new x.ctor(i, x.name, x.strings, this, e) : x.type === 6 && (g = new ur(i, this, e)), this._$AV.push(g), x = s[++p];
      }
      a !== (x == null ? void 0 : x.index) && (i = ee.nextNode(), a++);
    }
    return ee.currentNode = oe, o;
  }
  p(e) {
    let r = 0;
    for (const s of this._$AV) s !== void 0 && (s.strings !== void 0 ? (s._$AI(e, s, r), r += s.strings.length - 2) : s._$AI(e[r])), r++;
  }
}
class tt {
  get _$AU() {
    var e;
    return ((e = this._$AM) == null ? void 0 : e._$AU) ?? this._$Cv;
  }
  constructor(e, r, s, o) {
    this.type = 2, this._$AH = v, this._$AN = void 0, this._$AA = e, this._$AB = r, this._$AM = s, this.options = o, this._$Cv = (o == null ? void 0 : o.isConnected) ?? !0;
  }
  get parentNode() {
    let e = this._$AA.parentNode;
    const r = this._$AM;
    return r !== void 0 && (e == null ? void 0 : e.nodeType) === 11 && (e = r.parentNode), e;
  }
  get startNode() {
    return this._$AA;
  }
  get endNode() {
    return this._$AB;
  }
  _$AI(e, r = this) {
    e = ye(this, e, r), He(e) ? e === v || e == null || e === "" ? (this._$AH !== v && this._$AR(), this._$AH = v) : e !== this._$AH && e !== L && this._(e) : e._$litType$ !== void 0 ? this.$(e) : e.nodeType !== void 0 ? this.T(e) : lr(e) ? this.k(e) : this._(e);
  }
  O(e) {
    return this._$AA.parentNode.insertBefore(e, this._$AB);
  }
  T(e) {
    this._$AH !== e && (this._$AR(), this._$AH = this.O(e));
  }
  _(e) {
    this._$AH !== v && He(this._$AH) ? this._$AA.nextSibling.data = e : this.T(oe.createTextNode(e)), this._$AH = e;
  }
  $(e) {
    var i;
    const { values: r, _$litType$: s } = e, o = typeof s == "number" ? this._$AC(e) : (s.el === void 0 && (s.el = Ie.createElement(Vo(s.h, s.h[0]), this.options)), s);
    if (((i = this._$AH) == null ? void 0 : i._$AD) === o) this._$AH.p(r);
    else {
      const a = new dr(o, this), p = a.u(this.options);
      a.p(r), this.T(p), this._$AH = a;
    }
  }
  _$AC(e) {
    let r = ko.get(e.strings);
    return r === void 0 && ko.set(e.strings, r = new Ie(e)), r;
  }
  k(e) {
    Yt(this._$AH) || (this._$AH = [], this._$AR());
    const r = this._$AH;
    let s, o = 0;
    for (const i of e) o === r.length ? r.push(s = new tt(this.O(Te()), this.O(Te()), this, this.options)) : s = r[o], s._$AI(i), o++;
    o < r.length && (this._$AR(s && s._$AB.nextSibling, o), r.length = o);
  }
  _$AR(e = this._$AA.nextSibling, r) {
    var s;
    for ((s = this._$AP) == null ? void 0 : s.call(this, !1, !0, r); e !== this._$AB; ) {
      const o = mo(e).nextSibling;
      mo(e).remove(), e = o;
    }
  }
  setConnected(e) {
    var r;
    this._$AM === void 0 && (this._$Cv = e, (r = this._$AP) == null || r.call(this, e));
  }
}
class kt {
  get tagName() {
    return this.element.tagName;
  }
  get _$AU() {
    return this._$AM._$AU;
  }
  constructor(e, r, s, o, i) {
    this.type = 1, this._$AH = v, this._$AN = void 0, this.element = e, this.name = r, this._$AM = o, this.options = i, s.length > 2 || s[0] !== "" || s[1] !== "" ? (this._$AH = Array(s.length - 1).fill(new String()), this.strings = s) : this._$AH = v;
  }
  _$AI(e, r = this, s, o) {
    const i = this.strings;
    let a = !1;
    if (i === void 0) e = ye(this, e, r, 0), a = !He(e) || e !== this._$AH && e !== L, a && (this._$AH = e);
    else {
      const p = e;
      let x, g;
      for (e = i[0], x = 0; x < i.length - 1; x++) g = ye(this, p[s + x], r, x), g === L && (g = this._$AH[x]), a || (a = !He(g) || g !== this._$AH[x]), g === v ? e = v : e !== v && (e += (g ?? "") + i[x + 1]), this._$AH[x] = g;
    }
    a && !o && this.j(e);
  }
  j(e) {
    e === v ? this.element.removeAttribute(this.name) : this.element.setAttribute(this.name, e ?? "");
  }
}
class hr extends kt {
  constructor() {
    super(...arguments), this.type = 3;
  }
  j(e) {
    this.element[this.name] = e === v ? void 0 : e;
  }
}
class pr extends kt {
  constructor() {
    super(...arguments), this.type = 4;
  }
  j(e) {
    this.element.toggleAttribute(this.name, !!e && e !== v);
  }
}
class vr extends kt {
  constructor(e, r, s, o, i) {
    super(e, r, s, o, i), this.type = 5;
  }
  _$AI(e, r = this) {
    if ((e = ye(this, e, r, 0) ?? v) === L) return;
    const s = this._$AH, o = e === v && s !== v || e.capture !== s.capture || e.once !== s.once || e.passive !== s.passive, i = e !== v && (s === v || o);
    o && this.element.removeEventListener(this.name, this, s), i && this.element.addEventListener(this.name, this, e), this._$AH = e;
  }
  handleEvent(e) {
    var r;
    typeof this._$AH == "function" ? this._$AH.call(((r = this.options) == null ? void 0 : r.host) ?? this.element, e) : this._$AH.handleEvent(e);
  }
}
class ur {
  constructor(e, r, s) {
    this.element = e, this.type = 6, this._$AN = void 0, this._$AM = r, this.options = s;
  }
  get _$AU() {
    return this._$AM._$AU;
  }
  _$AI(e) {
    ye(this, e);
  }
}
const Ht = De.litHtmlPolyfillSupport;
Ht == null || Ht(Ie, tt), (De.litHtmlVersions ?? (De.litHtmlVersions = [])).push("3.3.3");
const xr = (t, e, r) => {
  const s = (r == null ? void 0 : r.renderBefore) ?? e;
  let o = s._$litPart$;
  if (o === void 0) {
    const i = (r == null ? void 0 : r.renderBefore) ?? null;
    s._$litPart$ = o = new tt(e.insertBefore(Te(), i), i, void 0, r ?? {});
  }
  return o._$AI(t), o;
};
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const te = globalThis;
let u = class extends me {
  constructor() {
    super(...arguments), this.renderOptions = { host: this }, this._$Do = void 0;
  }
  createRenderRoot() {
    var r;
    const e = super.createRenderRoot();
    return (r = this.renderOptions).renderBefore ?? (r.renderBefore = e.firstChild), e;
  }
  update(e) {
    const r = this.render();
    this.hasUpdated || (this.renderOptions.isConnected = this.isConnected), super.update(e), this._$Do = xr(r, this.renderRoot, this.renderOptions);
  }
  connectedCallback() {
    var e;
    super.connectedCallback(), (e = this._$Do) == null || e.setConnected(!0);
  }
  disconnectedCallback() {
    var e;
    super.disconnectedCallback(), (e = this._$Do) == null || e.setConnected(!1);
  }
  render() {
    return L;
  }
};
var Ao;
u._$litElement$ = !0, u.finalized = !0, (Ao = te.litElementHydrateSupport) == null || Ao.call(te, { LitElement: u });
const It = te.litElementPolyfillSupport;
It == null || It({ LitElement: u });
(te.litElementVersions ?? (te.litElementVersions = [])).push("4.2.2");
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const h = (t) => (e, r) => {
  r !== void 0 ? r.addInitializer(() => {
    customElements.define(t, e);
  }) : customElements.define(t, e);
};
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const fr = { attribute: !0, type: String, converter: ht, reflect: !1, hasChanged: Gt }, gr = (t = fr, e, r) => {
  const { kind: s, metadata: o } = r;
  let i = globalThis.litPropertyMetadata.get(o);
  if (i === void 0 && globalThis.litPropertyMetadata.set(o, i = /* @__PURE__ */ new Map()), s === "setter" && ((t = Object.create(t)).wrapped = !0), i.set(r.name, t), s === "accessor") {
    const { name: a } = r;
    return { set(p) {
      const x = e.get.call(this);
      e.set.call(this, p), this.requestUpdate(a, x, t, !0, p);
    }, init(p) {
      return p !== void 0 && this.C(a, void 0, t, p), p;
    } };
  }
  if (s === "setter") {
    const { name: a } = r;
    return function(p) {
      const x = this[a];
      e.call(this, p), this.requestUpdate(a, x, t, !0, p);
    };
  }
  throw Error("Unsupported decorator location: " + s);
};
function n(t) {
  return (e, r) => typeof r == "object" ? gr(t, e, r) : ((s, o, i) => {
    const a = o.hasOwnProperty(i);
    return o.constructor.createProperty(i, s), a ? Object.getOwnPropertyDescriptor(o, i) : void 0;
  })(t, e, r);
}
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
function O(t) {
  return n({ ...t, state: !0, attribute: !1 });
}
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const br = (t, e, r) => (r.configurable = !0, r.enumerable = !0, Reflect.decorate && typeof e != "object" && Object.defineProperty(t, e, r), r);
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
function Ae(t, e) {
  return (r, s, o) => {
    const i = (a) => {
      var p;
      return ((p = a.renderRoot) == null ? void 0 : p.querySelector(t)) ?? null;
    };
    return br(r, s, { get() {
      return i(this);
    } });
  };
}
/**
 * @license
 * Copyright 2017 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const Q = { ATTRIBUTE: 1, PROPERTY: 3, BOOLEAN_ATTRIBUTE: 4 }, Do = (t) => (...e) => ({ _$litDirective$: t, values: e });
class To {
  constructor(e) {
  }
  get _$AU() {
    return this._$AM._$AU;
  }
  _$AT(e, r, s) {
    this._$Ct = e, this._$AM = r, this._$Ci = s;
  }
  _$AS(e, r) {
    return this.update(e, r);
  }
  update(e, r) {
    return this.render(...r);
  }
}
/**
 * @license
 * Copyright 2018 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const Ho = Do(class extends To {
  constructor(t) {
    var e;
    if (super(t), t.type !== Q.ATTRIBUTE || t.name !== "class" || ((e = t.strings) == null ? void 0 : e.length) > 2) throw Error("`classMap()` can only be used in the `class` attribute and must be the only part in the attribute.");
  }
  render(t) {
    return " " + Object.keys(t).filter((e) => t[e]).join(" ") + " ";
  }
  update(t, [e]) {
    var s, o;
    if (this.st === void 0) {
      this.st = /* @__PURE__ */ new Set(), t.strings !== void 0 && (this.nt = new Set(t.strings.join(" ").split(/\s/).filter((i) => i !== "")));
      for (const i in e) e[i] && !((s = this.nt) != null && s.has(i)) && this.st.add(i);
      return this.render(e);
    }
    const r = t.element.classList;
    for (const i of this.st) i in e || (r.remove(i), this.st.delete(i));
    for (const i in e) {
      const a = !!e[i];
      a === this.st.has(i) || (o = this.nt) != null && o.has(i) || (a ? (r.add(i), this.st.add(i)) : (r.remove(i), this.st.delete(i)));
    }
    return L;
  }
});
/**
 * @license
 * Copyright 2018 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const f = (t) => t ?? v;
var mr = Object.defineProperty, yr = Object.getOwnPropertyDescriptor, de = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? yr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && mr(e, r, o), o;
};
let V = class extends u {
  constructor() {
    super(...arguments), this.variant = "brand", this.size = "md", this.type = "button", this.disabled = !1;
  }
  render() {
    const t = Ho({
      button: !0,
      [this.variant]: !0,
      [this.size]: !0
    });
    return this.href !== void 0 && !this.disabled ? l`
        <a
          class=${t}
          href=${this.href}
          target=${f(this.target)}
          rel=${f(this.target === "_blank" ? "noreferrer" : void 0)}
        >
          <slot></slot>
        </a>
      ` : l`
      <button class=${t} type=${this.type} ?disabled=${this.disabled}>
        <slot></slot>
      </button>
    `;
  }
};
V.styles = d`
    :host {
      display: inline-block;
    }

    :host([disabled]) {
      pointer-events: none;
    }

    .button {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: var(--vox-space-2);
      border: 1px solid transparent;
      border-radius: var(--vox-radius-full);
      font-family: var(--vox-font-family-base);
      font-weight: 600;
      line-height: 1;
      text-decoration: none;
      cursor: pointer;
      white-space: nowrap;
      transition:
        color var(--vox-transition-base),
        background-color var(--vox-transition-base),
        border-color var(--vox-transition-base);
    }

    .button:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .button:disabled {
      opacity: 0.5;
      cursor: not-allowed;
    }

    .sm {
      font-size: 12px;
      padding: 0 var(--vox-space-3);
      height: 28px;
    }

    .md {
      font-size: 14px;
      padding: 0 20px;
      height: 38px;
    }

    .lg {
      font-size: 16px;
      padding: 0 var(--vox-space-6);
      height: 48px;
    }

    .brand {
      background-color: var(--vox-color-brand-3);
      color: var(--vox-color-text-inverse);
    }

    .brand:hover:not(:disabled) {
      background-color: var(--vox-color-brand-2);
    }

    .alt {
      background-color: var(--vox-color-bg-soft);
      color: var(--vox-color-text-1);
      border-color: var(--vox-color-divider);
    }

    .alt:hover:not(:disabled) {
      border-color: var(--vox-color-brand-1);
      color: var(--vox-color-brand-1);
    }

    .danger {
      background-color: var(--vox-color-danger-3);
      color: var(--vox-color-text-inverse);
    }

    .danger:hover:not(:disabled) {
      background-color: var(--vox-color-danger-2);
    }

    .ghost {
      background-color: transparent;
      color: var(--vox-color-brand-1);
    }

    .ghost:hover:not(:disabled) {
      background-color: var(--vox-color-brand-soft);
    }

    /* Corner flattening when placed inside a <vox-input-group>. */
    :host([data-vox-group]) .button {
      height: 100%;
      border-radius: 0;
    }

    :host([data-vox-group='start']) .button {
      border-start-start-radius: var(--vox-radius-md);
      border-end-start-radius: var(--vox-radius-md);
    }

    :host([data-vox-group='end']) .button {
      border-start-end-radius: var(--vox-radius-md);
      border-end-end-radius: var(--vox-radius-md);
    }
  `;
de([
  n()
], V.prototype, "variant", 2);
de([
  n()
], V.prototype, "size", 2);
de([
  n()
], V.prototype, "href", 2);
de([
  n()
], V.prototype, "target", 2);
de([
  n()
], V.prototype, "type", 2);
de([
  n({ type: Boolean, reflect: !0 })
], V.prototype, "disabled", 2);
V = de([
  h("vox-button")
], V);
var wr = Object.defineProperty, $r = Object.getOwnPropertyDescriptor, Ot = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? $r(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && wr(e, r, o), o;
};
let we = class extends u {
  constructor() {
    super(...arguments), this.href = "#";
  }
  render() {
    const t = this.rel ?? (this.target === "_blank" ? "noreferrer" : void 0);
    return l`
      <a href=${this.href} target=${f(this.target)} rel=${f(t)}>
        <slot></slot>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M5 12h14" />
          <path d="m13 6 6 6-6 6" />
        </svg>
      </a>
    `;
  }
};
we.styles = d`
    :host {
      display: inline-block;
      font-family: var(--vox-font-family-base);
    }

    a {
      display: inline-flex;
      align-items: center;
      gap: var(--vox-space-2);
      color: var(--vox-color-brand-1);
      font-size: 15px;
      font-weight: 600;
      text-decoration: none;
    }

    a:hover {
      color: var(--vox-color-brand-2);
      text-decoration: underline;
    }

    a:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
      border-radius: var(--vox-radius-sm);
    }

    svg {
      width: 16px;
      height: 16px;
      transition: transform var(--vox-transition-fast);
    }

    a:hover svg {
      transform: translateX(3px);
    }

    /* The arrow means "onward", not "rightward", so it mirrors with the
       text. Once mirrored, a positive translateX nudges it leftward on
       screen — still "onward" — so the hover offset stays positive. The
       hover rule has to be repeated because the mirroring rule above
       outranks the unprefixed one on specificity. */
    :host(:dir(rtl)) svg {
      transform: scaleX(-1);
    }

    :host(:dir(rtl)) a:hover svg {
      transform: scaleX(-1) translateX(3px);
    }
  `;
Ot([
  n()
], we.prototype, "href", 2);
Ot([
  n()
], we.prototype, "target", 2);
Ot([
  n()
], we.prototype, "rel", 2);
we = Ot([
  h("vox-cta")
], we);
const Mt = d`
  :host {
    --vox-flip: 1;
  }

  :host(:dir(rtl)) {
    --vox-flip: -1;
  }
`;
function Io(t) {
  return getComputedStyle(t).direction === "rtl";
}
var _r = Object.defineProperty, Cr = Object.getOwnPropertyDescriptor, Lt = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Cr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && _r(e, r, o), o;
};
const Oo = "vox-theme", ct = "data-vox-theme";
let $e = class extends u {
  constructor() {
    super(...arguments), this.lightLabel = "Switch to dark theme", this.darkLabel = "Switch to light theme", this.dark = !1, this.media = window.matchMedia("(prefers-color-scheme: dark)"), this.handleSystemChange = (t) => {
      localStorage.getItem(Oo) || document.documentElement.setAttribute(ct, t.matches ? "dark" : "light");
    };
  }
  connectedCallback() {
    super.connectedCallback(), this.syncFromDocument(), this.observer = new MutationObserver(() => this.syncFromDocument()), this.observer.observe(document.documentElement, {
      attributes: !0,
      attributeFilter: [ct]
    }), this.media.addEventListener("change", this.handleSystemChange);
  }
  disconnectedCallback() {
    var t;
    super.disconnectedCallback(), (t = this.observer) == null || t.disconnect(), this.media.removeEventListener("change", this.handleSystemChange);
  }
  syncFromDocument() {
    const t = document.documentElement.getAttribute(ct) === "dark";
    this.dark = t, this.toggleAttribute("dark", t);
  }
  handleClick() {
    const t = this.dark ? "light" : "dark";
    document.documentElement.setAttribute(ct, t), localStorage.setItem(Oo, t), this.dispatchEvent(
      new CustomEvent("vox-theme-change", {
        detail: { theme: t },
        bubbles: !0,
        composed: !0
      })
    );
  }
  render() {
    const t = this.dark ? this.darkLabel : this.lightLabel;
    return l`
      <button
        type="button"
        role="switch"
        aria-checked=${this.dark}
        aria-label=${t}
        title=${t}
        @click=${this.handleClick}
      >
        <span class="track">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
          </svg>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79Z" />
          </svg>
          <span class="thumb"></span>
        </span>
      </button>
    `;
  }
};
$e.styles = [
  Mt,
  d`
      :host {
        display: inline-flex;
      }

      button {
        display: inline-flex;
        align-items: center;
        border: none;
        background: none;
        padding: 0;
        cursor: pointer;
        -webkit-tap-highlight-color: transparent;
      }

      button:focus-visible {
        outline: 2px solid var(--vox-color-brand-1);
        outline-offset: 2px;
        border-radius: var(--vox-radius-full);
      }

      .track {
        position: relative;
        display: inline-flex;
        align-items: center;
        justify-content: space-between;
        box-sizing: border-box;
        width: 44px;
        height: 24px;
        padding: 0 5px;
        border-radius: var(--vox-radius-full);
        background-color: var(--vox-color-bg-soft);
        border: 1px solid var(--vox-color-divider);
      }

      .track svg {
        position: relative;
        width: 13px;
        height: 13px;
        flex: none;
        color: var(--vox-color-text-3);
      }

      .thumb {
        position: absolute;
        top: 1px;
        inset-inline-start: 1px;
        width: 20px;
        height: 20px;
        border-radius: 50%;
        background-color: var(--vox-color-bg-elv);
        box-shadow: var(--vox-shadow-1);
        transition: transform var(--vox-transition-base);
      }

      :host([dark]) .thumb {
        transform: translateX(calc(20px * var(--vox-flip)));
      }
    `
];
Lt([
  n({ attribute: "light-label" })
], $e.prototype, "lightLabel", 2);
Lt([
  n({ attribute: "dark-label" })
], $e.prototype, "darkLabel", 2);
Lt([
  O()
], $e.prototype, "dark", 2);
$e = Lt([
  h("vox-theme-toggle")
], $e);
const q = {
  // Phase 1: shared UI baseline -----------------------------------------
  search: c`<circle cx="21" cy="21" r="13"/><path d="M30.5 30.5 L41 41"/>`,
  close: c`<path d="M14 14 L34 34 M34 14 L14 34"/>`,
  menu: c`<path d="M8 14 H40 M8 24 H40 M8 34 H40"/>`,
  "chevron-up": c`<path d="M14 28 L24 18 L34 28"/>`,
  "chevron-down": c`<path d="M14 20 L24 30 L34 20"/>`,
  "chevron-left": c`<path d="M28 14 L18 24 L28 34"/>`,
  "chevron-right": c`<path d="M20 14 L30 24 L20 34"/>`,
  "external-link": c`<path d="M36 26 V38 A4 4 0 0 1 32 42 H10 A4 4 0 0 1 6 38 V16 A4 4 0 0 1 10 12 H22"/><path d="M30 6 H42 V18"/><path d="M20 28 L42 6"/>`,
  copy: c`<rect x="8" y="14" width="24" height="24" rx="3"/><path d="M16 14 V10 A2 2 0 0 1 18 8 H38 A2 2 0 0 1 40 10 V30 A2 2 0 0 1 38 32 H34"/>`,
  check: c`<path d="M10 25 L20 35 L38 13"/>`,
  warning: c`<path d="M24 8 L44 40 H4 Z"/><path d="M24 20 V28"/><circle cx="24" cy="34" r="1.6" fill="currentColor" stroke="none"/>`,
  info: c`<circle cx="24" cy="24" r="17"/><path d="M24 22 V33"/><circle cx="24" cy="15.5" r="1.8" fill="currentColor" stroke="none"/>`,
  add: c`<path d="M24 10 V38 M10 24 H38"/>`,
  remove: c`<path d="M10 24 H38"/>`,
  edit: c`<path d="M30 8 L40 18 L18 40 L7 41 L8 30 Z"/><path d="M26 12 L36 22"/>`,
  delete: c`<path d="M10 14 H38"/><path d="M17 14 V9 A2 2 0 0 1 19 7 H29 A2 2 0 0 1 31 9 V14"/><path d="M13 14 L15 40 A2 2 0 0 0 17 42 H31 A2 2 0 0 0 33 40 L35 14"/><path d="M20 21 V35 M28 21 V35"/>`,
  filter: c`<path d="M6 10 H42 L28 26 V38 L20 42 V26 Z"/>`,
  sort: c`<path d="M14 30 V10 M14 10 L8 16 M14 10 L20 16"/><path d="M34 18 V38 M34 38 L28 32 M34 38 L40 32"/>`,
  calendar: c`<rect x="6" y="10" width="36" height="32" rx="3"/><path d="M6 20 H42"/><path d="M15 6 V14 M33 6 V14"/><circle cx="15" cy="28" r="1.6" fill="currentColor" stroke="none"/><circle cx="24" cy="28" r="1.6" fill="currentColor" stroke="none"/><circle cx="33" cy="28" r="1.6" fill="currentColor" stroke="none"/>`,
  clock: c`<circle cx="24" cy="24" r="17"/><path d="M24 14 V24 L32 29"/>`,
  person: c`<circle cx="24" cy="16" r="8"/><path d="M8 42 C8 31 15 26 24 26 C33 26 40 31 40 42"/>`,
  people: c`<circle cx="17" cy="16" r="7"/><circle cx="33" cy="18" r="6"/><path d="M4 41 C4 31 10 27 17 27 C21 27 24 28.3 26.3 30.5"/><path d="M24 41 C24 32 29 28 37 28 C43 28 44 32 44 41"/>`,
  lock: c`<rect x="10" y="21" width="28" height="21" rx="3"/><path d="M16 21 V15 A8 8 0 0 1 32 15 V21"/><circle cx="24" cy="31" r="2.2" fill="currentColor" stroke="none"/>`,
  eye: c`<path d="M4 24 C10 12 20 8 24 8 C28 8 38 12 44 24 C38 36 28 40 24 40 C20 40 10 36 4 24 Z"/><circle cx="24" cy="24" r="6"/>`,
  "eye-slash": c`<path d="M4 24 C10 12 20 8 24 8 C28 8 38 12 44 24 C38 36 28 40 24 40 C20 40 10 36 4 24 Z"/><circle cx="24" cy="24" r="6"/><path d="M6 6 L42 42"/>`,
  refresh: c`<path d="M46 8 L46 20 L34 20"/><path d="M2 40 L2 28 L14 28"/><path d="M7.02 18 A18 18 0 0 1 36.72 11.28 L46 20"/><path d="M2 28 L11.28 36.72 A18 18 0 0 0 40.98 30"/>`,
  // Phase 2: OpenVox marketing site --------------------------------------
  community: c`<circle cx="24" cy="10" r="5"/><circle cx="10" cy="34" r="5"/><circle cx="38" cy="34" r="5"/><path d="M24 15 L14 30 M24 15 L34 30 M15 34 H33"/>`,
  book: c`<path d="M24 12 C20 8 12 7 6 9 V37 C12 35 20 36 24 40 C28 36 36 35 42 37 V9 C36 7 28 8 24 12 Z"/><path d="M24 12 V40"/>`,
  terminal: c`<rect x="6" y="9" width="36" height="30" rx="3"/><path d="M14 19 L21 24 L14 29"/><path d="M25 30 H33"/>`,
  shield: c`<path d="M24 6 L40 12 V22 C40 33 33 40 24 43 C15 40 8 33 8 22 V12 Z"/><path d="M17 23 L22 28 L32 17"/>`,
  roadmap: c`<path d="M6 38 C14 38 14 26 22 26 C30 26 30 14 38 14"/><circle cx="6" cy="38" r="3" fill="currentColor" stroke="none"/><circle cx="22" cy="26" r="3" fill="currentColor" stroke="none"/><circle cx="38" cy="14" r="3" fill="currentColor" stroke="none"/>`,
  help: c`<circle cx="24" cy="24" r="17"/><path d="M18 18 C18 13 30 13 30 19 C30 24 24 23 24 29"/><circle cx="24" cy="35" r="1.8" fill="currentColor" stroke="none"/>`,
  repository: c`<rect x="7" y="10" width="34" height="28" rx="3"/><path d="M18 20 L13 24 L18 28 M30 20 L35 24 L30 28"/>`,
  star: c`<path d="M24 6 L29 19 L43 19 L32 28 L36 42 L24 34 L12 42 L16 28 L5 19 L19 19 Z"/>`,
  chat: c`<path d="M8 10 H40 A2 2 0 0 1 42 12 V30 A2 2 0 0 1 40 32 H20 L12 40 V32 H8 A2 2 0 0 1 6 30 V12 A2 2 0 0 1 8 10 Z"/><path d="M14 18 H34 M14 24 H28"/>`,
  heart: c`<path d="M24 41 C10 32 4 23 4 15.5 C4 9 9 5 15 5 C19.5 5 22.5 7.5 24 11 C25.5 7.5 28.5 5 33 5 C39 5 44 9 44 15.5 C44 23 38 32 24 41 Z"/>`,
  // Phase 3: module registry (Forge replacement) -------------------------
  module: c`<rect x="8" y="16" width="32" height="24" rx="3"/><path d="M8 24 H40"/><path d="M20 16 L24 24 L28 16"/>`,
  tag: c`<path d="M6 10 H26 L42 26 L26 42 H6 Z"/><circle cx="15" cy="19" r="3" fill="currentColor" stroke="none"/>`,
  dependency: c`<rect x="6" y="19" width="20" height="10" rx="5"/><rect x="22" y="19" width="20" height="10" rx="5"/>`,
  verified: c`<path d="M24 5 L31 10 L39 9 L40 17 L46 24 L40 31 L39 39 L31 38 L24 43 L17 38 L9 39 L8 31 L2 24 L8 17 L9 9 L17 10 Z"/><path d="M16 24 L21 29 L32 18"/>`,
  archived: c`<rect x="6" y="6" width="36" height="10" rx="2"/><rect x="10" y="16" width="28" height="26" rx="2"/><path d="M20 26 H28"/>`,
  publish: c`<path d="M24 6 V28 M24 6 L16 14 M24 6 L32 14"/><path d="M8 32 V38 A2 2 0 0 0 10 40 H38 A2 2 0 0 0 40 38 V32"/>`,
  changelog: c`<path d="M10 6 H28 L36 14 V42 H10 Z"/><path d="M28 6 V14 H36"/><path d="M16 24 H24"/><circle cx="34" cy="34" r="7"/><path d="M34 30 V34 L37 36"/>`,
  vulnerability: c`<path d="M24 6 L40 12 V22 C40 33 33 40 24 43 C15 40 8 33 8 22 V12 Z"/><path d="M24 16 V26"/><circle cx="24" cy="32" r="1.8" fill="currentColor" stroke="none"/>`,
  gauge: c`<path d="M6 34 A18 18 0 0 1 42 34"/><path d="M24 34 L34 20"/><circle cx="24" cy="34" r="2.2" fill="currentColor" stroke="none"/>`,
  "file-tree": c`<path d="M6 12 H18 L22 17 H42 V38 H6 Z"/><path d="M26 24 H36 M26 30 H36"/>`,
  "check-circle": c`<circle cx="24" cy="24" r="17"/><path d="M15 24 L21 30 L33 17"/>`,
  "x-circle": c`<circle cx="24" cy="24" r="17"/><path d="M18 18 L30 30 M30 18 L18 30"/>`,
  fork: c`<circle cx="14" cy="10" r="4"/><circle cx="34" cy="10" r="4"/><circle cx="24" cy="38" r="4"/><path d="M14 14 V22 L24 32 M34 14 V22 L24 32 M24 32 V34"/>`,
  trending: c`<path d="M6 34 L18 22 L26 28 L42 10"/><path d="M32 10 H42 V20"/>`,
  collection: c`<rect x="10" y="6" width="28" height="10" rx="2"/><rect x="6" y="19" width="36" height="10" rx="2"/><rect x="10" y="32" width="28" height="10" rx="2"/>`,
  // Phase 4: fleet console (Puppet Enterprise replacement) ---------------
  dashboard: c`<rect x="6" y="6" width="18" height="14" rx="2"/><rect x="28" y="6" width="14" height="8" rx="2"/><rect x="28" y="18" width="14" height="14" rx="2"/><rect x="6" y="24" width="18" height="18" rx="2"/>`,
  node: c`<rect x="10" y="14" width="28" height="20" rx="3"/><path d="M16 22 H22 M16 27 H22"/><circle cx="32" cy="24" r="2" fill="currentColor" stroke="none"/>`,
  "node-group": c`<rect x="6" y="10" width="24" height="9" rx="2"/><rect x="12" y="21" width="24" height="9" rx="2"/><rect x="18" y="32" width="24" height="9" rx="2"/>`,
  pulse: c`<path d="M4 24 H14 L19 12 L27 36 L32 24 H44"/>`,
  compliance: c`<rect x="9" y="6" width="30" height="36" rx="3"/><path d="M16 16 L19 19 L26 12 M16 26 L19 29 L26 22 M16 36 H30"/>`,
  report: c`<path d="M10 6 H28 L36 14 V42 H10 Z"/><path d="M28 6 V14 H36"/><path d="M16 34 V28 M22 34 V24 M28 34 V30"/>`,
  "activity-log": c`<path d="M14 8 V40"/><circle cx="14" cy="12" r="3" fill="currentColor" stroke="none"/><circle cx="14" cy="24" r="3" fill="currentColor" stroke="none"/><circle cx="14" cy="36" r="3" fill="currentColor" stroke="none"/><path d="M22 12 H40 M22 24 H40 M22 36 H34"/>`,
  bell: c`<path d="M12 32 V22 A12 12 0 0 1 36 22 V32 L40 38 H8 Z"/><path d="M20 38 A4 4 0 0 0 28 38"/>`,
  orchestrate: c`<circle cx="24" cy="24" r="17"/><path d="M19 15 L33 24 L19 33 Z"/>`,
  plan: c`<rect x="6" y="8" width="24" height="32" rx="3"/><path d="M12 16 H24 M12 22 H24 M12 28 H20"/><path d="M32 24 H44 M38 18 L44 24 L38 30"/>`,
  badge: c`<rect x="6" y="10" width="36" height="28" rx="3"/><circle cx="17" cy="21" r="5"/><path d="M10 32 C10 26 13 24 17 24 C21 24 24 26 24 32"/><path d="M30 18 H38 M30 24 H38 M30 30 H36"/>`,
  audit: c`<path d="M10 6 H26 L34 14 V42 H10 Z"/><path d="M26 6 V14 H34"/><path d="M16 24 H24 M16 30 H22"/><circle cx="33" cy="33" r="6"/><path d="M37.5 37.5 L43 43"/>`,
  key: c`<circle cx="16" cy="24" r="9"/><path d="M23 24 H42 M34 24 V31 M40 24 V29"/>`,
  layers: c`<path d="M24 6 L44 16 L24 26 L4 16 Z"/><path d="M4 26 L24 36 L44 26"/><path d="M4 34 L24 44 L44 34"/>`,
  classifier: c`<path d="M6 10 H24 L40 26 L24 42 H6 Z"/><circle cx="14" cy="18" r="3" fill="currentColor" stroke="none"/><circle cx="32" cy="26" r="3" fill="currentColor" stroke="none"/>`,
  deploy: c`<path d="M24 8 V34"/><path d="M24 8 L15 20 M24 8 L33 20"/><path d="M10 40 H38"/>`,
  metrics: c`<path d="M6 40 H42"/><path d="M6 40 V6"/><path d="M10 30 L18 22 L26 27 L38 12"/>`,
  schedule: c`<rect x="6" y="10" width="28" height="30" rx="3"/><path d="M6 18 H34"/><path d="M14 6 V14 M26 6 V14"/><circle cx="34" cy="34" r="10"/><path d="M34 28 V34 L38 37"/>`,
  backup: c`<path d="M24 6 V26 M24 26 L16 18 M24 26 L32 18"/><rect x="8" y="30" width="32" height="12" rx="2"/><path d="M8 36 H40"/>`,
  webhook: c`<circle cx="12" cy="14" r="6"/><circle cx="36" cy="34" r="6"/><path d="M17 17 L31 31"/><path d="M22 22 L20 28 L26 26 L24 32"/>`,
  organization: c`<rect x="10" y="10" width="28" height="32" rx="2"/><path d="M17 18 H21 M27 18 H31 M17 26 H21 M27 26 H31 M17 34 H21 M27 34 H31"/>`,
  drift: c`<rect x="6" y="12" width="20" height="20" rx="3"/><rect x="22" y="16" width="20" height="20" rx="3"/><path d="M20 24 H28"/>`,
  // Added later: consolidated from docs pages that predated vox-icon ------
  blocks: c`<rect x="7" y="7" width="15" height="15" rx="2.5"/><rect x="26" y="7" width="15" height="15" rx="2.5"/><rect x="7" y="26" width="15" height="15" rx="2.5"/><rect x="26" y="26" width="15" height="15" rx="2.5"/>`,
  plug: c`<path d="M16 6 V18 M32 6 V18 M12 18 H36 V28 C36 34 30 38 24 38 C18 38 12 34 12 28 Z"/><path d="M24 38 V44"/>`,
  ballot: c`<rect x="8" y="18" width="32" height="24" rx="2.5"/><path d="M8 26 H40"/><path d="M24 10 V26"/><path d="M18 6 L24 12 L30 6"/>`,
  sun: c`<circle cx="24" cy="24" r="8"/><path d="M24 4v4M24 40v4M9.86 9.86l2.82 2.82M35.32 35.32l2.82 2.82M4 24h4M40 24h4M12.68 35.32l-2.82 2.82M38.14 9.86l-2.82 2.82"/>`,
  moon: c`<path d="M42 25.58A18 18 0 1 1 22.42 6 14 14 0 0 0 42 25.58Z"/>`,
  github: c`<g transform="translate(4,4) scale(2.5)" fill="currentColor" stroke="none"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></g>`,
  accessibility: c`<circle cx="24" cy="24" r="18"/><circle cx="24" cy="16" r="2.6" fill="currentColor" stroke="none"/><path d="M14 21 H34 M24 21 V32 M24 25 L18 34 M24 25 L30 34"/>`,
  settings: c`<circle cx="24" cy="24" r="7"/><path d="M24 6 V12 M24 36 V42 M6 24 H12 M36 24 H42 M11 11 L15.2 15.2 M32.8 32.8 L37 37 M37 11 L32.8 15.2 M15.2 32.8 L11 37"/>`
};
var kr = Object.defineProperty, Or = Object.getOwnPropertyDescriptor, ot = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Or(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && kr(e, r, o), o;
};
let re = class extends u {
  constructor() {
    super(...arguments), this.name = "info", this.size = "md", this.flipRtl = !1;
  }
  render() {
    const t = q[this.name];
    return t ? l`
      <svg
        viewBox="0 0 48 48"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        role=${this.label ? "img" : v}
        aria-hidden=${this.label ? v : "true"}
        aria-label=${this.label ?? v}
      >
        ${t}
      </svg>
    ` : v;
  }
};
re.styles = d`
    :host {
      display: inline-flex;
      flex: none;
      color: inherit;
    }

    svg {
      display: block;
    }

    :host([size='sm']) svg {
      width: 16px;
      height: 16px;
    }

    :host([size='md']) svg {
      width: 20px;
      height: 20px;
    }

    :host([size='lg']) svg {
      width: 24px;
      height: 24px;
    }

    :host([size='xl']) svg {
      width: 48px;
      height: 48px;
    }

    :host([flip-rtl]:dir(rtl)) svg {
      transform: scaleX(-1);
    }
  `;
ot([
  n()
], re.prototype, "name", 2);
ot([
  n({ reflect: !0 })
], re.prototype, "size", 2);
ot([
  n()
], re.prototype, "label", 2);
ot([
  n({ type: Boolean, attribute: "flip-rtl", reflect: !0 })
], re.prototype, "flipRtl", 2);
re = ot([
  h("vox-icon")
], re);
var Mr = Object.defineProperty, he = (t, e, r, s) => {
  for (var o = void 0, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = a(e, r, o) || o);
  return o && Mr(e, r, o), o;
};
const uo = class uo extends u {
  constructor() {
    super(), this.invalid = !1, this.name = "", this.label = "", this.note = "", this.disabled = !1, this.required = !1, this.hostLabel = "", this.internals = this.attachInternals();
  }
  get form() {
    return this.internals.form;
  }
  get validity() {
    return this.internals.validity;
  }
  get validationMessage() {
    return this.internals.validationMessage;
  }
  checkValidity() {
    return this.internals.checkValidity();
  }
  reportValidity() {
    return this.internals.reportValidity();
  }
  /** Mirror a native inner control's validity onto the host element. */
  syncValidity(e) {
    this.internals.setValidity(e.validity, e.validationMessage, e), this.invalid = !e.validity.valid;
  }
  renderLabel(e) {
    return this.label ? l`
      <label class="label" for=${e}>
        ${this.label}${this.required ? l`<span class="required-mark" aria-hidden="true"> *</span>` : v}
      </label>
    ` : v;
  }
  /**
   * Accessible name for the inner control when no visible `label` is set:
   * a host `aria-label` if there is one, else the component's own
   * translatable default.
   */
  fallbackName(e) {
    return this.hostLabel || e;
  }
  /** `note`'s id when present, for `aria-describedby` on the native control. */
  get noteId() {
    return this.note ? "note" : void 0;
  }
  renderNote() {
    return this.note ? l`<p class="note" id="note">${this.note}</p>` : v;
  }
};
uo.formAssociated = !0;
let y = uo;
he([
  O()
], y.prototype, "invalid");
he([
  n()
], y.prototype, "name");
he([
  n()
], y.prototype, "label");
he([
  n()
], y.prototype, "note");
he([
  n({ type: Boolean, reflect: !0 })
], y.prototype, "disabled");
he([
  n({ type: Boolean, reflect: !0 })
], y.prototype, "required");
he([
  n({ attribute: "aria-label" })
], y.prototype, "hostLabel");
const pe = d`
  :host {
    display: block;
    font-family: var(--vox-font-family-base);
  }

  :host([disabled]) {
    opacity: 0.6;
    pointer-events: none;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: var(--vox-space-1);
  }

  .label {
    font-size: 14px;
    font-weight: 600;
    color: var(--vox-color-text-1);
  }

  .required-mark {
    color: var(--vox-color-danger-1);
  }

  .note {
    margin: 0;
    font-size: 12px;
    color: var(--vox-color-text-2);
  }

  .control {
    box-sizing: border-box;
    width: 100%;
    background-color: var(--vox-color-bg);
    border: 1px solid var(--vox-color-border);
    border-radius: var(--vox-radius-md);
    color: var(--vox-color-text-1);
    font-family: inherit;
    font-size: 14px;
    line-height: 1.5;
    padding: var(--vox-space-2) var(--vox-space-3);
    transition:
      border-color var(--vox-transition-fast),
      box-shadow var(--vox-transition-fast);
  }

  .control:focus {
    outline: none;
    border-color: var(--vox-color-brand-1);
    box-shadow: 0 0 0 3px var(--vox-color-brand-soft);
  }

  .control[aria-invalid='true'] {
    border-color: var(--vox-color-danger-1);
  }

  .control[aria-invalid='true']:focus {
    border-color: var(--vox-color-danger-1);
    box-shadow: 0 0 0 3px var(--vox-color-danger-soft);
  }

  /* Corner flattening when placed inside a <vox-input-group>. */
  :host([data-vox-group]) .control {
    border-radius: 0;
  }

  :host([data-vox-group='start']) .control {
    border-radius: var(--vox-radius-md) 0 0 var(--vox-radius-md);
  }

  :host([data-vox-group='end']) .control {
    border-radius: 0 var(--vox-radius-md) var(--vox-radius-md) 0;
  }
`, Ro = d`
  :host {
    display: block;
    font-family: var(--vox-font-family-base);
  }

  :host([disabled]) {
    opacity: 0.6;
    pointer-events: none;
  }

  .check {
    display: inline-flex;
    align-items: flex-start;
    gap: var(--vox-space-2);
    cursor: pointer;
    font-size: 14px;
    line-height: 1.5;
    color: var(--vox-color-text-1);
  }

  input {
    position: absolute;
    width: 1px;
    height: 1px;
    opacity: 0;
    margin: 0;
  }
`;
var Lr = Object.defineProperty, Ar = Object.getOwnPropertyDescriptor, At = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ar(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Lr(e, r, o), o;
};
let _e = class extends y {
  constructor() {
    super(...arguments), this.checked = !1, this.value = "on", this.requiredMessage = "Please check this box.";
  }
  formResetCallback() {
    this.checked = !1;
  }
  updated() {
    this.internals.setFormValue(this.checked ? this.value : null), this.invalid = this.required && !this.checked, this.internals.setValidity(
      this.invalid ? { valueMissing: !0 } : {},
      this.requiredMessage,
      this.renderRoot.querySelector("input") ?? void 0
    );
  }
  handleChange(t) {
    this.checked = t.target.checked, this.dispatchEvent(new Event("change", { bubbles: !0 }));
  }
  render() {
    return l`
      <label class="check">
        <input
          type="checkbox"
          .checked=${this.checked}
          ?disabled=${this.disabled}
          ?required=${this.required}
          aria-invalid=${this.invalid ? "true" : "false"}
          @change=${this.handleChange}
        />
        <span class="box" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="4" stroke-linecap="round" stroke-linejoin="round">
            <path d="m4 12 5 5L20 6" />
          </svg>
        </span>
        <span class="text"><slot></slot></span>
      </label>
    `;
  }
};
_e.styles = [
  Ro,
  d`
      .box {
        flex: none;
        display: flex;
        align-items: center;
        justify-content: center;
        width: 18px;
        height: 18px;
        margin-top: 2px;
        border: 1px solid var(--vox-color-border);
        border-radius: var(--vox-radius-sm);
        background-color: var(--vox-color-bg);
        color: var(--vox-color-text-inverse);
        transition:
          background-color var(--vox-transition-fast),
          border-color var(--vox-transition-fast);
      }

      .box svg {
        width: 12px;
        height: 12px;
        opacity: 0;
      }

      input:checked + .box {
        background-color: var(--vox-color-brand-3);
        border-color: var(--vox-color-brand-3);
      }

      input:checked + .box svg {
        opacity: 1;
      }

      input:focus-visible + .box {
        outline: 2px solid var(--vox-color-brand-1);
        outline-offset: 2px;
      }
    `
];
At([
  n({ type: Boolean, reflect: !0 })
], _e.prototype, "checked", 2);
At([
  n()
], _e.prototype, "value", 2);
At([
  n({ attribute: "required-message" })
], _e.prototype, "requiredMessage", 2);
_e = At([
  h("vox-checkbox")
], _e);
/**
 * @license
 * Copyright 2020 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const Pr = (t) => t.strings === void 0, Er = {}, Sr = (t, e = Er) => t._$AH = e;
/**
 * @license
 * Copyright 2020 Google LLC
 * SPDX-License-Identifier: BSD-3-Clause
 */
const Pt = Do(class extends To {
  constructor(t) {
    if (super(t), t.type !== Q.PROPERTY && t.type !== Q.ATTRIBUTE && t.type !== Q.BOOLEAN_ATTRIBUTE) throw Error("The `live` directive is not allowed on child or event bindings");
    if (!Pr(t)) throw Error("`live` bindings can only contain a single expression");
  }
  render(t) {
    return t;
  }
  update(t, [e]) {
    if (e === L || e === v) return e;
    const r = t.element, s = t.name;
    if (t.type === Q.PROPERTY) {
      if (e === r[s]) return L;
    } else if (t.type === Q.BOOLEAN_ATTRIBUTE) {
      if (!!e === r.hasAttribute(s)) return L;
    } else if (t.type === Q.ATTRIBUTE && r.getAttribute(s) === e + "") return L;
    return Sr(t), e;
  }
});
var zr = Object.defineProperty, jr = Object.getOwnPropertyDescriptor, _ = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? jr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && zr(e, r, o), o;
};
let w = class extends y {
  constructor() {
    super(...arguments), this.value = "", this.allowCustom = !1, this.emptyText = "No matches", this.fallbackLabel = "combobox", this.optionsLabel = "options", this.requiredMessage = "Please select an option.", this.countText = "{n} options available", this.countTextOne = "{n} option available", this.query = "", this.open = !1, this.activeIndex = -1, this.options = [];
  }
  get filtered() {
    const t = this.query.trim().toLowerCase();
    return !t || t === this.selectedLabel.toLowerCase() ? this.options : this.options.filter((e) => e.label.toLowerCase().includes(t));
  }
  get selectedLabel() {
    var t;
    return ((t = this.options.find((e) => e.value === this.value)) == null ? void 0 : t.label) ?? "";
  }
  willUpdate(t) {
    var e;
    t.has("value") && ((e = this.shadowRoot) == null ? void 0 : e.activeElement) === null && (this.query = this.selectedLabel);
  }
  formResetCallback() {
    this.value = "", this.query = "", this.close();
  }
  updated() {
    this.internals.setFormValue(this.value || null), this.invalid = this.required && !this.value, this.internals.setValidity(
      this.invalid ? { valueMissing: !0 } : {},
      this.requiredMessage,
      this.inputEl
    );
  }
  focus(t) {
    var e;
    (e = this.inputEl) == null || e.focus(t);
  }
  readOptions() {
    this.options = [...this.querySelectorAll("option")].map((t) => {
      var e;
      return {
        value: t.value,
        label: ((e = t.textContent) == null ? void 0 : e.trim()) ?? "",
        disabled: t.disabled
      };
    }), this.value && !this.query && (this.query = this.selectedLabel);
  }
  openList() {
    if (this.open || this.disabled) return;
    this.open = !0;
    const t = this.filtered.findIndex((e) => e.value === this.value);
    this.activeIndex = t;
  }
  close() {
    this.open = !1, this.activeIndex = -1;
  }
  select(t) {
    t.disabled || (this.value = t.value, this.query = t.label, this.close(), this.dispatchEvent(new Event("change", { bubbles: !0 })));
  }
  moveActive(t) {
    const e = this.filtered;
    if (e.length === 0 || e.filter((o) => !o.disabled).length === 0) return;
    let s = this.activeIndex;
    for (let o = 0; o < e.length && (s = (s + t + e.length) % e.length, !!e[s].disabled); o++)
      ;
    this.activeIndex = s, this.scrollActiveIntoView();
  }
  scrollActiveIntoView() {
    this.updateComplete.then(() => {
      var t, e;
      (e = (t = this.listboxEl) == null ? void 0 : t.querySelector("[data-active]")) == null || e.scrollIntoView({ block: "nearest" });
    });
  }
  handleInput(t) {
    this.query = t.target.value, this.openList(), this.activeIndex = -1, this.allowCustom && (this.value = this.query);
  }
  handleKeydown(t) {
    switch (t.key) {
      case "ArrowDown":
        t.preventDefault(), this.open ? this.moveActive(1) : (this.openList(), this.activeIndex === -1 && this.moveActive(1));
        break;
      case "ArrowUp":
        t.preventDefault(), this.open || (this.openList(), this.activeIndex = this.filtered.length), this.moveActive(-1);
        break;
      case "Home":
        if (!this.open) return;
        t.preventDefault(), this.activeIndex = -1, this.moveActive(1);
        break;
      case "End":
        if (!this.open) return;
        t.preventDefault(), this.activeIndex = this.filtered.length, this.moveActive(-1);
        break;
      case "Enter": {
        if (!this.open) return;
        const e = this.filtered[this.activeIndex];
        e && (t.preventDefault(), this.select(e));
        break;
      }
      case "Escape":
        t.preventDefault(), this.open ? this.close() : (this.value || this.query) && (this.query = "", this.value = "", this.dispatchEvent(new Event("change", { bubbles: !0 })));
        break;
      case "Tab":
        this.close();
        break;
    }
  }
  handleBlur() {
    if (this.close(), !this.allowCustom) {
      if (this.query === "") {
        this.value && (this.value = "", this.dispatchEvent(new Event("change", { bubbles: !0 })));
        return;
      }
      this.query = this.selectedLabel;
    }
  }
  formatCount(t) {
    return (t === 1 ? this.countTextOne : this.countText).replace("{n}", String(t));
  }
  optionId(t) {
    return `option-${t}`;
  }
  render() {
    const t = this.filtered, e = this.open && this.activeIndex >= 0 ? this.optionId(this.activeIndex) : void 0;
    return l`
      <div class="field">
        ${this.renderLabel("combobox")}
        <div class="combo">
          <input
            id="combobox"
            class="control"
            type="text"
            role="combobox"
            .value=${Pt(this.query)}
            placeholder=${f(this.placeholder)}
            autocomplete="off"
            aria-expanded=${this.open ? "true" : "false"}
            aria-controls="listbox"
            aria-autocomplete="list"
            aria-activedescendant=${f(e)}
            aria-label=${this.label ? v : this.fallbackName(this.fallbackLabel)}
            aria-describedby=${f(this.noteId)}
            aria-invalid=${this.invalid ? "true" : "false"}
            ?required=${this.required}
            ?disabled=${this.disabled}
            @input=${this.handleInput}
            @keydown=${this.handleKeydown}
            @blur=${this.handleBlur}
            @mousedown=${this.openList}
          />
          <ul
            class="listbox"
            id="listbox"
            role="listbox"
            aria-label=${this.label || this.hostLabel || this.optionsLabel}
            ?hidden=${!this.open}
          >
            ${t.length === 0 ? l`<li class="empty" role="presentation">${this.emptyText}</li>` : t.map(
      (r, s) => l`
                    <li
                      id=${this.optionId(s)}
                      class=${Ho({ option: !0 })}
                      role="option"
                      aria-selected=${r.value === this.value ? "true" : "false"}
                      aria-disabled=${r.disabled ? "true" : "false"}
                      ?data-active=${s === this.activeIndex}
                      @mousedown=${(o) => {
        o.preventDefault(), this.select(r);
      }}
                    >
                      ${r.label}
                    </li>
                  `
    )}
          </ul>
        </div>
        ${this.renderNote()}
        <span class="sr-only" role="status" aria-live="polite">
          ${this.open ? this.formatCount(t.length) : ""}
        </span>
      </div>
      <div hidden><slot @slotchange=${this.readOptions}></slot></div>
    `;
  }
};
w.styles = [
  pe,
  d`
      /*
       * The popup anchors to this shell, not to .field: an absolutely
       * positioned child of a flex container takes its static position from
       * the container's content-box origin, which would put it over the label.
       */
      .combo {
        position: relative;
      }

      .control {
        padding-inline-end: var(--vox-space-8);
        background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='16' height='16' viewBox='0 0 24 24' fill='none' stroke='%23808080' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E");
        background-repeat: no-repeat;
        /* background-position has no logical keywords, so the chevron is
           placed physically and flipped to the other edge in RTL. */
        background-position: right var(--vox-space-3) center;
      }

      :host(:dir(rtl)) .control {
        background-position: left var(--vox-space-3) center;
      }

      .listbox {
        position: absolute;
        z-index: 20;
        top: calc(100% + var(--vox-space-1));
        inset-inline: 0;
        margin: 0;
        padding: var(--vox-space-1);
        max-height: 15rem;
        overflow-y: auto;
        list-style: none;
        background-color: var(--vox-color-bg-elv);
        border: 1px solid var(--vox-color-border);
        border-radius: var(--vox-radius-md);
        box-shadow: 0 4px 12px rgb(0 0 0 / 12%);
      }

      .option {
        padding: var(--vox-space-2) var(--vox-space-3);
        border-radius: var(--vox-radius-sm);
        font-size: 14px;
        line-height: 1.5;
        color: var(--vox-color-text-1);
        cursor: pointer;
      }

      /*
       * Focus stays on the input, so the active option is styled rather than
       * focused. Colour alone can't carry it (WCAG 1.4.1) — the selected
       * option also gets a check mark.
       */
      .option[data-active] {
        background-color: var(--vox-color-brand-soft);
        outline: 2px solid var(--vox-color-brand-1);
        outline-offset: -2px;
      }

      .option[aria-selected='true'] {
        font-weight: 600;
      }

      .option[aria-selected='true']::after {
        content: ' ✓';
        color: var(--vox-color-brand-1);
      }

      .option[aria-disabled='true'] {
        color: var(--vox-color-text-3);
        cursor: not-allowed;
      }

      .empty {
        padding: var(--vox-space-2) var(--vox-space-3);
        font-size: 14px;
        color: var(--vox-color-text-2);
      }

      /* Announced, never shown. */
      .sr-only {
        position: absolute;
        width: 1px;
        height: 1px;
        padding: 0;
        margin: -1px;
        overflow: hidden;
        clip-path: inset(50%);
        white-space: nowrap;
      }
    `
];
_([
  n()
], w.prototype, "value", 2);
_([
  n()
], w.prototype, "placeholder", 2);
_([
  n({ type: Boolean, attribute: "allow-custom" })
], w.prototype, "allowCustom", 2);
_([
  n({ attribute: "empty-text" })
], w.prototype, "emptyText", 2);
_([
  n({ attribute: "fallback-label" })
], w.prototype, "fallbackLabel", 2);
_([
  n({ attribute: "options-label" })
], w.prototype, "optionsLabel", 2);
_([
  n({ attribute: "required-message" })
], w.prototype, "requiredMessage", 2);
_([
  n({ attribute: "count-text" })
], w.prototype, "countText", 2);
_([
  n({ attribute: "count-text-one" })
], w.prototype, "countTextOne", 2);
_([
  O()
], w.prototype, "query", 2);
_([
  O()
], w.prototype, "open", 2);
_([
  O()
], w.prototype, "activeIndex", 2);
_([
  O()
], w.prototype, "options", 2);
_([
  Ae("input")
], w.prototype, "inputEl", 2);
_([
  Ae(".listbox")
], w.prototype, "listboxEl", 2);
w = _([
  h("vox-combobox")
], w);
var Vr = Object.defineProperty, Dr = Object.getOwnPropertyDescriptor, K = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Dr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Vr(e, r, o), o;
};
let P = class extends y {
  constructor() {
    super(...arguments), this.multiple = !1, this.buttonLabel = "Choose a file", this.emptyText = "No file selected", this.requiredMessage = "Please select a file.", this.fileNames = [];
  }
  formResetCallback() {
    this.fileNames = [], this.inputEl && (this.inputEl.value = ""), this.internals.setFormValue(null);
  }
  /*
   * A required field is invalid from first render, not only once the user
   * has been through the picker — otherwise an untouched form submits.
   * Also called straight from handleChange so a `change` listener reading
   * checkValidity() sees the new state rather than the previous render's.
   */
  updated() {
    this.syncRequired();
  }
  syncRequired() {
    this.invalid = this.required && this.fileNames.length === 0, this.internals.setValidity(
      this.invalid ? { valueMissing: !0 } : {},
      this.requiredMessage,
      this.inputEl
    );
  }
  handleChange() {
    const t = [...this.inputEl.files ?? []];
    this.fileNames = t.map((r) => r.name);
    const e = new FormData();
    for (const r of t) e.append(this.name, r);
    this.internals.setFormValue(t.length > 0 ? e : null), this.syncRequired(), this.dispatchEvent(new Event("change", { bubbles: !0 }));
  }
  render() {
    return l`
      <div class="field">
        ${this.renderLabel("file")}
        <label>
          <input
            id="file"
            type="file"
            accept=${f(this.accept)}
            ?multiple=${this.multiple}
            ?disabled=${this.disabled}
            aria-describedby=${f(this.noteId)}
            aria-invalid=${this.invalid ? "true" : "false"}
            @change=${this.handleChange}
          />
          <span class="picker">
            <span class="button">${this.buttonLabel}</span>
            <span class="names">
              ${this.fileNames.length > 0 ? this.fileNames.join(", ") : this.emptyText}
            </span>
          </span>
        </label>
        ${this.renderNote()}
      </div>
    `;
  }
};
P.styles = [
  pe,
  d`
      input {
        position: absolute;
        width: 1px;
        height: 1px;
        opacity: 0;
      }

      .picker {
        display: flex;
        align-items: center;
        gap: var(--vox-space-3);
        flex-wrap: wrap;
      }

      .button {
        display: inline-flex;
        align-items: center;
        padding: 0 var(--vox-space-4);
        height: 34px;
        background-color: var(--vox-color-bg-soft);
        border: 1px dashed var(--vox-color-border);
        border-radius: var(--vox-radius-md);
        color: var(--vox-color-text-1);
        font-size: 14px;
        font-weight: 600;
        cursor: pointer;
        transition:
          border-color var(--vox-transition-fast),
          color var(--vox-transition-fast);
      }

      .button:hover {
        border-color: var(--vox-color-brand-1);
        color: var(--vox-color-brand-1);
      }

      input:focus-visible ~ .picker .button {
        outline: 2px solid var(--vox-color-brand-1);
        outline-offset: 2px;
      }

      .names {
        font-size: 13px;
        color: var(--vox-color-text-2);
      }
    `
];
K([
  n()
], P.prototype, "accept", 2);
K([
  n({ type: Boolean })
], P.prototype, "multiple", 2);
K([
  n({ attribute: "button-label" })
], P.prototype, "buttonLabel", 2);
K([
  n({ attribute: "empty-text" })
], P.prototype, "emptyText", 2);
K([
  n({ attribute: "required-message" })
], P.prototype, "requiredMessage", 2);
K([
  O()
], P.prototype, "fileNames", 2);
K([
  Ae("input")
], P.prototype, "inputEl", 2);
P = K([
  h("vox-file-input")
], P);
var Tr = Object.defineProperty, Hr = Object.getOwnPropertyDescriptor, k = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Hr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Tr(e, r, o), o;
};
const Ir = {
  text: "text input",
  email: "email address",
  number: "number",
  password: "password",
  search: "search",
  tel: "telephone number",
  url: "web address",
  date: "date",
  time: "time",
  "datetime-local": "date and time",
  month: "month",
  week: "week"
};
let $ = class extends y {
  constructor() {
    super(...arguments), this.type = "text", this.value = "", this.readonly = !1, this.fallbackLabel = "";
  }
  get accessibleName() {
    return this.fallbackName(
      this.fallbackLabel || Ir[this.type] || `${this.type} input`
    );
  }
  formResetCallback() {
    this.value = "";
  }
  updated() {
    this.internals.setFormValue(this.value);
    const t = this.renderRoot.querySelector("input");
    t && this.syncValidity(t);
  }
  focus(t) {
    var e;
    (e = this.renderRoot.querySelector("input")) == null || e.focus(t);
  }
  handleInput(t) {
    this.value = t.target.value;
  }
  handleChange() {
    this.dispatchEvent(new Event("change", { bubbles: !0 }));
  }
  render() {
    return l`
      <div class="field">
        ${this.renderLabel("input")}
        <input
          id="input"
          class="control"
          type=${this.type}
          min=${f(this.min)}
          max=${f(this.max)}
          step=${f(this.step)}
          .value=${Pt(this.value)}
          placeholder=${f(this.placeholder)}
          autocomplete=${f(this.autocomplete)}
          pattern=${f(this.pattern)}
          minlength=${f(this.minlength)}
          maxlength=${f(this.maxlength)}
          inputmode=${f(this.inputmode)}
          ?required=${this.required}
          ?readonly=${this.readonly}
          ?disabled=${this.disabled}
          aria-label=${this.label ? v : this.accessibleName}
          aria-describedby=${f(this.noteId)}
          aria-invalid=${this.invalid ? "true" : "false"}
          @input=${this.handleInput}
          @change=${this.handleChange}
        />
        ${this.renderNote()}
      </div>
    `;
  }
};
$.styles = pe;
k([
  n()
], $.prototype, "type", 2);
k([
  n()
], $.prototype, "value", 2);
k([
  n()
], $.prototype, "placeholder", 2);
k([
  n()
], $.prototype, "autocomplete", 2);
k([
  n({ type: Boolean, reflect: !0 })
], $.prototype, "readonly", 2);
k([
  n()
], $.prototype, "min", 2);
k([
  n()
], $.prototype, "max", 2);
k([
  n()
], $.prototype, "step", 2);
k([
  n()
], $.prototype, "pattern", 2);
k([
  n()
], $.prototype, "minlength", 2);
k([
  n()
], $.prototype, "maxlength", 2);
k([
  n()
], $.prototype, "inputmode", 2);
k([
  n({ attribute: "fallback-label" })
], $.prototype, "fallbackLabel", 2);
$ = k([
  h("vox-input")
], $);
var Rr = Object.getOwnPropertyDescriptor, qr = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Rr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = a(o) || o);
  return o;
};
let Rt = class extends u {
  handleSlotChange(t) {
    const e = t.target.assignedElements();
    e.forEach((r, s) => {
      const o = s === 0 ? "start" : s === e.length - 1 ? "end" : "middle";
      r.setAttribute("data-vox-group", o);
    });
  }
  render() {
    return l`
      <div class="group" role="group">
        <slot @slotchange=${this.handleSlotChange}></slot>
      </div>
    `;
  }
};
Rt.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .group {
      display: flex;
      align-items: stretch;
    }

    ::slotted(*) {
      flex: none;
    }

    ::slotted(vox-input),
    ::slotted(vox-select) {
      flex: 1 1 auto;
      min-width: 0;
    }

    ::slotted(span) {
      display: inline-flex;
      align-items: center;
      padding: 0 var(--vox-space-3);
      background-color: var(--vox-color-bg-soft);
      border: 1px solid var(--vox-color-border);
      color: var(--vox-color-text-2);
      font-size: 14px;
      white-space: nowrap;
    }

    /* "start"/"end" are inline-relative, so the rounded corners and the
       seam that is dropped where the addon meets the field both follow
       the writing direction rather than the screen. */
    ::slotted(span[data-vox-group='start']) {
      border-start-start-radius: var(--vox-radius-md);
      border-end-start-radius: var(--vox-radius-md);
      border-start-end-radius: 0;
      border-end-end-radius: 0;
      border-inline-end: none;
    }

    ::slotted(span[data-vox-group='end']) {
      border-start-start-radius: 0;
      border-end-start-radius: 0;
      border-start-end-radius: var(--vox-radius-md);
      border-end-end-radius: var(--vox-radius-md);
      border-inline-start: none;
    }
  `;
Rt = qr([
  h("vox-input-group")
], Rt);
var Nr = Object.defineProperty, Br = Object.getOwnPropertyDescriptor, Et = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Br(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Nr(e, r, o), o;
};
let Ce = class extends u {
  constructor() {
    super(...arguments), this.value = "", this.checked = !1, this.disabled = !1;
  }
  select() {
    this.disabled || this.dispatchEvent(
      new CustomEvent("vox-radio-select", { bubbles: !0, composed: !0 })
    );
  }
  handleKeydown(t) {
    (t.key === " " || t.key === "Enter") && (t.preventDefault(), this.select());
  }
  render() {
    return l`
      <span
        class="radio"
        role="radio"
        aria-checked=${this.checked ? "true" : "false"}
        aria-disabled=${this.disabled ? "true" : "false"}
        tabindex=${this.checked ? "0" : "-1"}
        @click=${this.select}
        @keydown=${this.handleKeydown}
      >
        <span class="circle" aria-hidden="true"></span>
        <span class="text"><slot></slot></span>
      </span>
    `;
  }
};
Ce.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    :host([disabled]) {
      opacity: 0.6;
      pointer-events: none;
    }

    .radio {
      display: inline-flex;
      align-items: flex-start;
      gap: var(--vox-space-2);
      cursor: pointer;
      font-size: 14px;
      line-height: 1.5;
      color: var(--vox-color-text-1);
    }

    .radio:focus {
      outline: none;
    }

    .circle {
      flex: none;
      box-sizing: border-box;
      width: 18px;
      height: 18px;
      margin-top: 2px;
      border: 1px solid var(--vox-color-border);
      border-radius: 50%;
      background-color: var(--vox-color-bg);
      transition:
        border-color var(--vox-transition-fast),
        box-shadow var(--vox-transition-fast);
    }

    :host([checked]) .circle {
      border-color: var(--vox-color-brand-3);
      border-width: 5px;
    }

    .radio:focus-visible .circle {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }
  `;
Et([
  n()
], Ce.prototype, "value", 2);
Et([
  n({ type: Boolean, reflect: !0 })
], Ce.prototype, "checked", 2);
Et([
  n({ type: Boolean, reflect: !0 })
], Ce.prototype, "disabled", 2);
Ce = Et([
  h("vox-radio")
], Ce);
var Ur = Object.defineProperty, Zr = Object.getOwnPropertyDescriptor, Jt = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Zr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Ur(e, r, o), o;
};
let Re = class extends y {
  constructor() {
    super(...arguments), this.value = "", this.requiredMessage = "Please select an option.";
  }
  get radios() {
    return [...this.querySelectorAll("vox-radio")];
  }
  formResetCallback() {
    this.value = "";
  }
  updated() {
    this.internals.setFormValue(this.value || null), this.invalid = this.required && !this.value, this.internals.setValidity(
      this.invalid ? { valueMissing: !0 } : {},
      this.requiredMessage,
      this
    ), this.syncRadios();
  }
  syncRadios() {
    const t = this.radios, e = t.some((s) => s.value === this.value && this.value !== ""), r = t.find((s) => !s.disabled);
    t.forEach((s) => {
      var i, a;
      s.checked = this.value !== "" && s.value === this.value;
      const o = e ? s.checked : s === r;
      (a = (i = s.shadowRoot) == null ? void 0 : i.querySelector(".radio")) == null || a.setAttribute("tabindex", o ? "0" : "-1");
    });
  }
  handleSelect(t) {
    const e = t.target;
    !(e instanceof HTMLElement) || e.tagName !== "VOX-RADIO" || (t.stopPropagation(), this.value !== e.value && (this.value = e.value, this.dispatchEvent(new Event("change", { bubbles: !0 }))));
  }
  handleKeydown(t) {
    var x, g;
    const e = Io(this) ? -1 : 1, s = {
      ArrowDown: 1,
      ArrowUp: -1,
      ArrowRight: e,
      ArrowLeft: -e
    }[t.key];
    if (!s) return;
    t.preventDefault();
    const o = this.radios.filter((m) => !m.disabled);
    if (o.length === 0) return;
    const i = o.findIndex((m) => m.checked), a = (Math.max(i, 0) + s + o.length) % o.length, p = o[a];
    p.select(), (g = (x = p.shadowRoot) == null ? void 0 : x.querySelector(".radio")) == null || g.focus();
  }
  render() {
    return l`
      <div
        class="field"
        role="radiogroup"
        aria-label=${this.label || v}
        aria-describedby=${f(this.noteId)}
        aria-invalid=${this.invalid ? "true" : "false"}
        aria-required=${this.required ? "true" : "false"}
      >
        ${this.label ? l`<span class="label">
              ${this.label}${this.required ? l`<span class="required-mark" aria-hidden="true"> *</span>` : ""}
            </span>` : ""}
        <div
          class="options"
          @vox-radio-select=${this.handleSelect}
          @keydown=${this.handleKeydown}
        >
          <slot @slotchange=${this.syncRadios}></slot>
        </div>
        ${this.renderNote()}
      </div>
    `;
  }
};
Re.styles = [
  pe,
  d`
      .options {
        display: flex;
        flex-direction: column;
        gap: var(--vox-space-2);
        margin-top: var(--vox-space-1);
      }
    `
];
Jt([
  n()
], Re.prototype, "value", 2);
Jt([
  n({ attribute: "required-message" })
], Re.prototype, "requiredMessage", 2);
Re = Jt([
  h("vox-radio-group")
], Re);
var Fr = Object.defineProperty, Kr = Object.getOwnPropertyDescriptor, T = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Kr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Fr(e, r, o), o;
};
let A = class extends y {
  constructor() {
    super(...arguments), this.value = "", this.min = "0", this.max = "100", this.step = "1", this.showValue = !1, this.unit = "", this.fallbackLabel = "slider", this.defaultValue = "";
  }
  connectedCallback() {
    if (super.connectedCallback(), this.value === "") {
      const t = (Number(this.min) + Number(this.max)) / 2;
      this.value = String(Number.isFinite(t) ? t : this.min);
    }
    this.defaultValue = this.value;
  }
  formResetCallback() {
    this.value = this.defaultValue;
  }
  updated() {
    this.internals.setFormValue(this.value), this.inputEl && this.syncValidity(this.inputEl);
  }
  focus(t) {
    var e;
    (e = this.inputEl) == null || e.focus(t);
  }
  handleInput(t) {
    this.value = t.target.value;
  }
  handleChange() {
    this.dispatchEvent(new Event("change", { bubbles: !0 }));
  }
  render() {
    const t = this.unit ? `${this.value}${this.unit}` : this.value;
    return l`
      <div class="field">
        ${this.renderLabel("range")}
        <div class="row">
          <input
            id="range"
            class="control"
            type="range"
            min=${this.min}
            max=${this.max}
            step=${this.step}
            .value=${Pt(this.value)}
            ?disabled=${this.disabled}
            aria-label=${this.label ? v : this.fallbackName(this.fallbackLabel)}
            aria-valuetext=${f(this.unit ? t : void 0)}
            aria-describedby=${f(this.noteId)}
            aria-invalid=${this.invalid ? "true" : "false"}
            @input=${this.handleInput}
            @change=${this.handleChange}
          />
          ${this.showValue ? l`<span class="readout" aria-hidden="true">${t}</span>` : v}
        </div>
        ${this.renderNote()}
      </div>
    `;
  }
};
A.styles = [
  pe,
  d`
      .row {
        display: flex;
        align-items: center;
        gap: var(--vox-space-3);
      }

      .readout {
        flex: none;
        min-width: 3.5ch;
        font-size: 14px;
        font-variant-numeric: tabular-nums;
        color: var(--vox-color-text-2);
        text-align: end;
      }

      input.control {
        appearance: none;
        -webkit-appearance: none;
        padding: 0;
        border: none;
        background: transparent;
        cursor: pointer;
        /* Room for the thumb's focus ring at both ends of the track. */
        height: 24px;
      }

      input.control:focus {
        outline: none;
        border: none;
        box-shadow: none;
      }

      input.control:disabled {
        cursor: not-allowed;
      }

      /*
       * Track and thumb need vendor-prefixed selectors, and a browser drops
       * the whole rule if it doesn't recognise one — so no grouping here.
       */
      input.control::-webkit-slider-runnable-track {
        height: 6px;
        border-radius: var(--vox-radius-full);
        /* 3:1 against the page background, per WCAG 1.4.11. */
        background-color: var(--vox-color-border);
      }

      input.control::-moz-range-track {
        height: 6px;
        border-radius: var(--vox-radius-full);
        background-color: var(--vox-color-border);
      }

      input.control::-webkit-slider-thumb {
        appearance: none;
        -webkit-appearance: none;
        width: 20px;
        height: 20px;
        margin-top: -7px;
        border: 2px solid var(--vox-color-bg);
        border-radius: var(--vox-radius-full);
        background-color: var(--vox-color-brand-1);
        transition: box-shadow var(--vox-transition-fast);
      }

      input.control::-moz-range-thumb {
        width: 20px;
        height: 20px;
        border: 2px solid var(--vox-color-bg);
        border-radius: var(--vox-radius-full);
        background-color: var(--vox-color-brand-1);
        transition: box-shadow var(--vox-transition-fast);
      }

      input.control:focus-visible::-webkit-slider-thumb {
        box-shadow: 0 0 0 3px var(--vox-color-brand-soft);
      }

      input.control:focus-visible::-moz-range-thumb {
        box-shadow: 0 0 0 3px var(--vox-color-brand-soft);
      }

      @media (prefers-reduced-motion: reduce) {
        input.control::-webkit-slider-thumb,
        input.control::-moz-range-thumb {
          transition: none;
        }
      }
    `
];
T([
  n()
], A.prototype, "value", 2);
T([
  n()
], A.prototype, "min", 2);
T([
  n()
], A.prototype, "max", 2);
T([
  n()
], A.prototype, "step", 2);
T([
  n({ type: Boolean, attribute: "show-value" })
], A.prototype, "showValue", 2);
T([
  n()
], A.prototype, "unit", 2);
T([
  n({ attribute: "fallback-label" })
], A.prototype, "fallbackLabel", 2);
T([
  Ae("input")
], A.prototype, "inputEl", 2);
A = T([
  h("vox-range")
], A);
var Wr = Object.defineProperty, Xr = Object.getOwnPropertyDescriptor, ve = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Xr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Wr(e, r, o), o;
};
let D = class extends y {
  constructor() {
    super(...arguments), this.value = "", this.multiple = !1, this.values = [], this.fallbackLabel = "options";
  }
  formResetCallback() {
    this.value = "", this.values = [], this.syncOptions();
  }
  updated() {
    this.internals.setFormValue(this.multiple ? this.formData() : this.value), this.selectEl && this.syncValidity(this.selectEl);
  }
  focus(t) {
    var e;
    (e = this.selectEl) == null || e.focus(t);
  }
  /**
   * A multi-select submits one entry per selection, which only FormData can
   * express. Without a `name` there is nothing to key them on, so submit
   * nothing — matching a native select with no name.
   */
  formData() {
    if (!this.name) return null;
    const t = new FormData();
    for (const e of this.values) t.append(this.name, e);
    return t;
  }
  syncOptions() {
    if (!this.selectEl) return;
    const t = this.renderRoot.querySelector("slot");
    if (t) {
      if (this.selectEl.replaceChildren(
        ...t.assignedElements().filter((e) => e instanceof HTMLOptionElement || e instanceof HTMLOptGroupElement).map((e) => e.cloneNode(!0))
      ), this.multiple) {
        const e = new Set(this.values);
        for (const r of this.selectEl.options)
          r.selected = e.has(r.value);
        this.values = this.selected();
        return;
      }
      this.value && (this.selectEl.value = this.value), this.value = this.selectEl.value;
    }
  }
  selected() {
    return [...this.selectEl.selectedOptions].map((t) => t.value);
  }
  handleChange() {
    this.multiple ? (this.values = this.selected(), this.value = this.values[0] ?? "") : this.value = this.selectEl.value, this.dispatchEvent(new Event("change", { bubbles: !0 }));
  }
  render() {
    return l`
      <div class="field">
        ${this.renderLabel("select")}
        <select
          id="select"
          class="control"
          ?multiple=${this.multiple}
          size=${f(this.multiple ? this.size ?? 4 : void 0)}
          ?required=${this.required}
          ?disabled=${this.disabled}
          aria-label=${this.label ? v : this.fallbackName(this.fallbackLabel)}
          aria-describedby=${f(this.noteId)}
          aria-invalid=${this.invalid ? "true" : "false"}
          @change=${this.handleChange}
        ></select>
        ${this.renderNote()}
      </div>
      <div hidden><slot @slotchange=${this.syncOptions}></slot></div>
    `;
  }
};
D.styles = [
  pe,
  d`
      select.control {
        appearance: none;
        padding-inline-end: var(--vox-space-8);
        background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='16' height='16' viewBox='0 0 24 24' fill='none' stroke='%23808080' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E");
        background-repeat: no-repeat;
        /* background-position has no logical keywords, so the chevron is
           placed physically and flipped to the other edge in RTL. */
        background-position: right var(--vox-space-3) center;
        cursor: pointer;
      }

      :host(:dir(rtl)) select.control {
        background-position: left var(--vox-space-3) center;
      }

      /* A list box has no collapsed affordance, so drop the chevron. */
      :host([multiple]) select.control {
        appearance: none;
        padding-inline-end: var(--vox-space-3);
        background-image: none;
        cursor: default;
      }

      :host([multiple]) select.control option {
        padding: var(--vox-space-1) var(--vox-space-2);
      }
    `
];
ve([
  n()
], D.prototype, "value", 2);
ve([
  n({ type: Boolean, reflect: !0 })
], D.prototype, "multiple", 2);
ve([
  n({ type: Number })
], D.prototype, "size", 2);
ve([
  n({ type: Array })
], D.prototype, "values", 2);
ve([
  n({ attribute: "fallback-label" })
], D.prototype, "fallbackLabel", 2);
ve([
  Ae("select")
], D.prototype, "selectEl", 2);
D = ve([
  h("vox-select")
], D);
var Gr = Object.defineProperty, Yr = Object.getOwnPropertyDescriptor, Qt = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Yr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Gr(e, r, o), o;
};
let qe = class extends y {
  constructor() {
    super(...arguments), this.checked = !1, this.value = "on";
  }
  formResetCallback() {
    this.checked = !1;
  }
  updated() {
    this.internals.setFormValue(this.checked ? this.value : null);
  }
  handleChange(t) {
    this.checked = t.target.checked, this.dispatchEvent(new Event("change", { bubbles: !0 }));
  }
  render() {
    return l`
      <label class="check">
        <input
          type="checkbox"
          role="switch"
          .checked=${this.checked}
          ?disabled=${this.disabled}
          @change=${this.handleChange}
        />
        <span class="track" aria-hidden="true"></span>
        <span class="text"><slot></slot></span>
      </label>
    `;
  }
};
qe.styles = [
  Mt,
  Ro,
  d`
      .track {
        flex: none;
        position: relative;
        width: 36px;
        height: 20px;
        margin-top: 1px;
        border-radius: var(--vox-radius-full);
        background-color: var(--vox-color-border);
        transition: background-color var(--vox-transition-fast);
      }

      .track::after {
        content: '';
        position: absolute;
        top: 2px;
        inset-inline-start: 2px;
        width: 16px;
        height: 16px;
        border-radius: 50%;
        background-color: var(--vox-color-bg);
        transition: transform var(--vox-transition-fast);
      }

      input:checked + .track {
        background-color: var(--vox-color-brand-3);
      }

      input:checked + .track::after {
        transform: translateX(calc(16px * var(--vox-flip)));
      }

      input:focus-visible + .track {
        outline: 2px solid var(--vox-color-brand-1);
        outline-offset: 2px;
      }
    `
];
Qt([
  n({ type: Boolean, reflect: !0 })
], qe.prototype, "checked", 2);
Qt([
  n()
], qe.prototype, "value", 2);
qe = Qt([
  h("vox-switch")
], qe);
var Jr = Object.defineProperty, Qr = Object.getOwnPropertyDescriptor, Pe = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Qr(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Jr(e, r, o), o;
};
let N = class extends y {
  constructor() {
    super(...arguments), this.value = "", this.rows = 4, this.readonly = !1, this.fallbackLabel = "text area";
  }
  formResetCallback() {
    this.value = "";
  }
  updated() {
    this.internals.setFormValue(this.value);
    const t = this.renderRoot.querySelector("textarea");
    t && this.syncValidity(t);
  }
  focus(t) {
    var e;
    (e = this.renderRoot.querySelector("textarea")) == null || e.focus(t);
  }
  handleInput(t) {
    this.value = t.target.value;
  }
  handleChange() {
    this.dispatchEvent(new Event("change", { bubbles: !0 }));
  }
  render() {
    return l`
      <div class="field">
        ${this.renderLabel("textarea")}
        <textarea
          id="textarea"
          class="control"
          rows=${this.rows}
          .value=${Pt(this.value)}
          placeholder=${f(this.placeholder)}
          ?required=${this.required}
          ?readonly=${this.readonly}
          ?disabled=${this.disabled}
          aria-label=${this.label ? v : this.fallbackName(this.fallbackLabel)}
          aria-describedby=${f(this.noteId)}
          aria-invalid=${this.invalid ? "true" : "false"}
          @input=${this.handleInput}
          @change=${this.handleChange}
        ></textarea>
        ${this.renderNote()}
      </div>
    `;
  }
};
N.styles = [
  pe,
  d`
      textarea.control {
        resize: vertical;
        min-height: 4em;
      }
    `
];
Pe([
  n()
], N.prototype, "value", 2);
Pe([
  n()
], N.prototype, "placeholder", 2);
Pe([
  n({ type: Number })
], N.prototype, "rows", 2);
Pe([
  n({ type: Boolean, reflect: !0 })
], N.prototype, "readonly", 2);
Pe([
  n({ attribute: "fallback-label" })
], N.prototype, "fallbackLabel", 2);
N = Pe([
  h("vox-textarea")
], N);
var es = Object.defineProperty, ts = Object.getOwnPropertyDescriptor, rt = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? ts(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && es(e, r, o), o;
};
let se = class extends u {
  constructor() {
    super(...arguments), this.alt = "", this.initials = "", this.size = "md";
  }
  render() {
    const t = !this.src && this.alt;
    return l`
      <span
        class="avatar"
        role=${t ? "img" : v}
        aria-label=${t ? this.alt : v}
      >
        ${this.src ? l`<img src=${this.src} alt=${this.alt} />` : this.initials}
      </span>
    `;
  }
};
se.styles = d`
    :host {
      display: inline-block;
    }

    .avatar {
      display: flex;
      align-items: center;
      justify-content: center;
      overflow: hidden;
      border-radius: 50%;
      background-color: var(--vox-color-accent-soft);
      color: var(--vox-color-accent-1);
      font-family: var(--vox-font-family-base);
      font-weight: 600;
      user-select: none;
    }

    img {
      width: 100%;
      height: 100%;
      object-fit: cover;
    }

    :host([size='sm']) .avatar {
      width: 28px;
      height: 28px;
      font-size: 11px;
    }

    :host([size='md']) .avatar {
      width: 40px;
      height: 40px;
      font-size: 14px;
    }

    :host([size='lg']) .avatar {
      width: 56px;
      height: 56px;
      font-size: 20px;
    }

    :host([size='xl']) .avatar {
      width: 80px;
      height: 80px;
      font-size: 28px;
    }
  `;
rt([
  n()
], se.prototype, "src", 2);
rt([
  n()
], se.prototype, "alt", 2);
rt([
  n()
], se.prototype, "initials", 2);
rt([
  n({ reflect: !0 })
], se.prototype, "size", 2);
se = rt([
  h("vox-avatar")
], se);
var os = Object.defineProperty, rs = Object.getOwnPropertyDescriptor, eo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? rs(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && os(e, r, o), o;
};
let Ne = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.reverse = !1, this.hasActions = !1;
  }
  handleActionsSlotChange(t) {
    const e = t.target;
    this.hasActions = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <div class="billboard">
        <div class="media"><slot name="media"></slot></div>
        <div class="content">
          <h2 class="heading">${this.heading}</h2>
          <div class="body"><slot></slot></div>
          <div class="actions ${this.hasActions ? "has-content" : ""}">
            <slot name="actions" @slotchange=${this.handleActionsSlotChange}></slot>
          </div>
        </div>
      </div>
    `;
  }
};
Ne.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .billboard {
      display: flex;
      gap: var(--vox-space-8);
      align-items: center;
      flex-wrap: wrap;
      padding: var(--vox-space-8);
      background-color: var(--vox-color-bg-soft);
      border-radius: var(--vox-radius-lg);
    }

    :host([reverse]) .billboard {
      flex-direction: row-reverse;
    }

    .media {
      flex: 1 1 280px;
      min-width: 0;
    }

    .media ::slotted(img) {
      display: block;
      max-width: 100%;
      border-radius: var(--vox-radius-md);
    }

    .content {
      flex: 1 1 320px;
      min-width: 0;
    }

    .heading {
      margin: 0 0 var(--vox-space-3);
      font-family: var(--vox-font-family-display);
      font-size: 28px;
      font-weight: 600;
      line-height: 1.3;
      color: var(--vox-color-text-1);
    }

    .body {
      font-size: 16px;
      line-height: 1.7;
      color: var(--vox-color-text-2);
    }

    .actions {
      display: flex;
      gap: var(--vox-space-3);
      flex-wrap: wrap;
      margin-top: var(--vox-space-6);
    }

    .actions:not(.has-content) {
      display: none;
    }
  `;
eo([
  n()
], Ne.prototype, "heading", 2);
eo([
  n({ type: Boolean, reflect: !0 })
], Ne.prototype, "reverse", 2);
Ne = eo([
  h("vox-billboard")
], Ne);
var ss = Object.defineProperty, is = Object.getOwnPropertyDescriptor, qo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? is(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && ss(e, r, o), o;
};
let vt = class extends u {
  constructor() {
    super(...arguments), this.label = "Breadcrumbs";
  }
  render() {
    return l`
      <nav aria-label=${this.label}>
        <slot></slot>
      </nav>
    `;
  }
};
vt.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    nav {
      display: flex;
      align-items: center;
      flex-wrap: wrap;
      font-size: 13px;
    }

    ::slotted(*) {
      color: var(--vox-color-text-2);
      text-decoration: none;
    }

    ::slotted(a:hover) {
      color: var(--vox-color-brand-1);
      text-decoration: underline;
    }

    ::slotted([aria-current='page']) {
      color: var(--vox-color-text-1);
      font-weight: 600;
    }

    ::slotted(*:not(:first-child))::before {
      content: '/';
      margin: 0 var(--vox-space-2);
      color: var(--vox-color-text-3);
    }
  `;
qo([
  n()
], vt.prototype, "label", 2);
vt = qo([
  h("vox-breadcrumbs")
], vt);
var as = Object.defineProperty, ns = Object.getOwnPropertyDescriptor, W = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? ns(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && as(e, r, o), o;
};
let E = class extends u {
  constructor() {
    super(...arguments), this.siteTitle = "", this.href = "/", this.navLabel = "Main", this.menuLabel = "Open menu", this.closeMenuLabel = "Close menu", this.mobileOpen = !1, this.collapsed = !1, this.lastWidth = -1, this.handleOutsideClick = (t) => {
      this.mobileOpen && !t.composedPath().includes(this) && (this.mobileOpen = !1);
    }, this.handleFocusOut = (t) => {
      const e = t.relatedTarget;
      this.mobileOpen && !(e && this.contains(e)) && (this.mobileOpen = !1);
    }, this.handleKeydown = (t) => {
      var e;
      t.key === "Escape" && this.mobileOpen && (this.mobileOpen = !1, (e = this.renderRoot.querySelector(".menu-toggle")) == null || e.focus());
    }, this.handleResize = (t) => {
      const e = t[t.length - 1].contentRect.width;
      e !== this.lastWidth && (this.lastWidth = e, this.measure());
    }, this.remeasure = () => {
      this.isConnected && this.measure();
    }, this.toggleMobileMenu = () => {
      this.mobileOpen = !this.mobileOpen;
    }, this.closeMobileMenu = () => {
      this.mobileOpen = !1;
    };
  }
  connectedCallback() {
    var t;
    super.connectedCallback(), document.addEventListener("click", this.handleOutsideClick), this.addEventListener("keydown", this.handleKeydown), this.addEventListener("focusout", this.handleFocusOut), this.narrowQuery = window.matchMedia("(max-width: 768px)"), this.narrowQuery.addEventListener("change", this.remeasure), (t = document.fonts) == null || t.ready.then(this.remeasure);
  }
  firstUpdated() {
    const t = this.renderRoot.querySelector(".sizer");
    t && (this.resizeObserver = new ResizeObserver(this.handleResize), this.resizeObserver.observe(t));
  }
  disconnectedCallback() {
    var t, e;
    super.disconnectedCallback(), (t = this.resizeObserver) == null || t.disconnect(), this.resizeObserver = void 0, (e = this.narrowQuery) == null || e.removeEventListener("change", this.remeasure), this.lastWidth = -1, document.removeEventListener("click", this.handleOutsideClick), this.removeEventListener("keydown", this.handleKeydown), this.removeEventListener("focusout", this.handleFocusOut);
  }
  /**
   * Decide whether to collapse. Temporarily lays the header out expanded on
   * a single row, reads whether it overflows, and restores the classes, all
   * before the browser paints, so the trial layout is never seen.
   */
  measure() {
    var r;
    const t = this.renderRoot.querySelector(".header");
    if (!t) return;
    let e = ((r = this.narrowQuery) == null ? void 0 : r.matches) ?? !1;
    if (!e) {
      const s = t.classList.contains("collapsed");
      t.classList.remove("collapsed"), t.classList.add("measuring");
      const o = getComputedStyle(t), i = t.clientWidth - parseFloat(o.paddingInlineStart) - parseFloat(o.paddingInlineEnd), a = t.querySelector(".brand").getBoundingClientRect(), p = t.querySelector("nav").getBoundingClientRect(), x = t.querySelector(".actions").getBoundingClientRect();
      e = Math.max(a.right, p.right, x.right) - Math.min(a.left, p.left, x.left) > i + 0.5, t.classList.remove("measuring"), t.classList.toggle("collapsed", s);
    }
    this.collapsed = e, e || (this.mobileOpen = !1);
  }
  render() {
    return l`
      <div class="sizer" aria-hidden="true"></div>
      <header class="header${this.collapsed ? " collapsed" : ""}">
        <a class="brand" href=${this.href}>
          <slot name="logo"></slot>
          ${this.siteTitle ? l`<span>${this.siteTitle}</span>` : v}
        </a>
        <button
          type="button"
          class="menu-toggle"
          aria-expanded=${this.mobileOpen ? "true" : "false"}
          aria-controls="nav-wrap"
          aria-label=${this.mobileOpen ? this.closeMenuLabel : this.menuLabel}
          @click=${this.toggleMobileMenu}
        >
          <svg
            class="menu-icon"
            viewBox="0 0 48 48"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            ${this.mobileOpen ? q.close : q.menu}
          </svg>
        </button>
        <div id="nav-wrap" class="nav-wrap${this.mobileOpen ? " open" : ""}">
          <nav aria-label=${this.navLabel}>
            <slot
              @click=${this.closeMobileMenu}
              @slotchange=${this.remeasure}
            ></slot>
          </nav>
          <div class="actions">
            <slot name="actions" @slotchange=${this.remeasure}></slot>
          </div>
        </div>
      </header>
    `;
  }
};
E.styles = d`
    :host {
      display: block;
      position: relative;
      font-family: var(--vox-font-family-base);
      background-color: var(--vox-color-bg);
      border-bottom: 1px solid var(--vox-color-divider);
    }

    /* Tracks the host's width with a fixed zero height, so the observer
       watching it never fires because the header itself got taller. */
    .sizer {
      position: absolute;
      inset-inline: 0;
      top: 0;
      height: 0;
      visibility: hidden;
      pointer-events: none;
    }

    .header {
      display: flex;
      align-items: center;
      gap: var(--vox-space-6);
      flex-wrap: wrap;
      max-width: 1280px;
      margin: 0 auto;
      padding: var(--vox-space-3) var(--vox-space-6);
    }

    .brand {
      display: inline-flex;
      align-items: center;
      gap: var(--vox-space-2);
      color: var(--vox-color-text-1);
      font-size: 16px;
      font-weight: 700;
      text-decoration: none;
    }

    .brand ::slotted(img),
    .brand ::slotted(svg) {
      height: 28px;
      width: auto;
    }

    .menu-toggle {
      display: none;
      align-items: center;
      justify-content: center;
      width: 36px;
      height: 36px;
      margin-inline-start: auto;
      padding: 0;
      background: none;
      border: none;
      border-radius: var(--vox-radius-sm);
      color: var(--vox-color-text-1);
      cursor: pointer;
    }

    .menu-toggle:hover {
      color: var(--vox-color-brand-1);
    }

    .menu-toggle:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .menu-icon {
      width: 22px;
      height: 22px;
    }

    .nav-wrap {
      display: contents;
    }

    nav {
      display: flex;
      align-items: center;
      gap: var(--vox-space-4);
      flex-wrap: wrap;
      flex: 1 1 auto;
    }

    nav ::slotted(a) {
      color: var(--vox-color-text-2);
      font-size: 14px;
      font-weight: 500;
      text-decoration: none;
      transition: color var(--vox-transition-fast);
    }

    nav ::slotted(a:hover) {
      color: var(--vox-color-brand-1);
    }

    nav ::slotted(a[aria-current='page']) {
      color: var(--vox-color-brand-1);
      font-weight: 600;
    }

    .actions {
      display: flex;
      align-items: center;
      gap: var(--vox-space-3);
    }

    /* Lays everything out on a single row so measure() can tell whether
       it fits. Applied only for the length of one synchronous layout read. */
    .header.measuring,
    .header.measuring nav,
    .header.measuring .actions {
      flex-wrap: nowrap;
      white-space: nowrap;
    }

    .header.measuring > *,
    .header.measuring nav,
    .header.measuring .actions {
      flex: none;
    }

    .header.collapsed .menu-toggle {
      display: inline-flex;
    }

    .header.collapsed .nav-wrap {
      display: none;
      width: 100%;
    }

    .header.collapsed .nav-wrap.open {
      display: flex;
      flex-direction: column;
      align-items: stretch;
      gap: var(--vox-space-4);
      margin-top: var(--vox-space-3);
      padding-top: var(--vox-space-4);
      border-top: 1px solid var(--vox-color-divider);
    }

    .header.collapsed nav {
      flex-direction: column;
      align-items: flex-start;
      gap: var(--vox-space-3);
    }

    .header.collapsed .actions {
      flex-direction: column;
      align-items: stretch;
    }
  `;
W([
  n({ attribute: "site-title" })
], E.prototype, "siteTitle", 2);
W([
  n()
], E.prototype, "href", 2);
W([
  n({ attribute: "nav-label" })
], E.prototype, "navLabel", 2);
W([
  n({ attribute: "menu-label" })
], E.prototype, "menuLabel", 2);
W([
  n({ attribute: "close-menu-label" })
], E.prototype, "closeMenuLabel", 2);
W([
  O()
], E.prototype, "mobileOpen", 2);
W([
  O()
], E.prototype, "collapsed", 2);
E = W([
  h("vox-header")
], E);
var ls = Object.defineProperty, cs = Object.getOwnPropertyDescriptor, X = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? cs(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && ls(e, r, o), o;
};
let S = class extends u {
  constructor() {
    super(...arguments), this.previousLabel = "", this.nextLabel = "", this.label = "Series", this.previousText = "Previous", this.nextText = "Next";
  }
  render() {
    return l`
      <nav aria-label=${this.label}>
        ${this.previousHref ? l`
              <a href=${this.previousHref} rel="prev">
                <span class="direction"
                  ><span class="arrow" aria-hidden="true">←</span>
                  ${this.previousText}</span
                >
                <span class="title">${this.previousLabel}</span>
              </a>
            ` : v}
        ${this.nextHref ? l`
              <a class="next" href=${this.nextHref} rel="next">
                <span class="direction"
                  >${this.nextText}
                  <span class="arrow" aria-hidden="true">→</span></span
                >
                <span class="title">${this.nextLabel}</span>
              </a>
            ` : v}
      </nav>
    `;
  }
};
S.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    nav {
      display: flex;
      justify-content: space-between;
      gap: var(--vox-space-4);
    }

    a {
      display: flex;
      flex-direction: column;
      gap: 2px;
      flex: 0 1 48%;
      padding: var(--vox-space-3) var(--vox-space-4);
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-md);
      text-decoration: none;
      transition: border-color var(--vox-transition-base);
    }

    a:hover,
    a:focus-visible {
      border-color: var(--vox-color-brand-1);
    }

    a:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .next {
      margin-inline-start: auto;
      text-align: end;
    }

    .direction {
      font-size: 12px;
      color: var(--vox-color-text-3);
    }

    /* The arrows mean "back"/"onward" along the text, and U+2190/U+2192
       are not mirrored by the bidi algorithm, so flip them ourselves. */
    .arrow {
      display: inline-block;
    }

    :host(:dir(rtl)) .arrow {
      transform: scaleX(-1);
    }

    .title {
      font-size: 14px;
      font-weight: 600;
      color: var(--vox-color-brand-1);
    }
  `;
X([
  n({ attribute: "previous-href" })
], S.prototype, "previousHref", 2);
X([
  n({ attribute: "previous-label" })
], S.prototype, "previousLabel", 2);
X([
  n({ attribute: "next-href" })
], S.prototype, "nextHref", 2);
X([
  n({ attribute: "next-label" })
], S.prototype, "nextLabel", 2);
X([
  n()
], S.prototype, "label", 2);
X([
  n({ attribute: "previous-text" })
], S.prototype, "previousText", 2);
X([
  n({ attribute: "next-text" })
], S.prototype, "nextText", 2);
S = X([
  h("vox-series-nav")
], S);
var ds = Object.defineProperty, hs = Object.getOwnPropertyDescriptor, z = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? hs(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && ds(e, r, o), o;
};
let ke = class extends u {
  constructor() {
    super(...arguments), this.label = "Section", this.toggleLabel = "Menu", this.mobileOpen = !1, this.handleOutsideClick = (t) => {
      this.mobileOpen && !t.composedPath().includes(this) && (this.mobileOpen = !1);
    }, this.handleFocusOut = (t) => {
      const e = t.relatedTarget;
      this.mobileOpen && !(e && this.contains(e)) && (this.mobileOpen = !1);
    }, this.handleKeydown = (t) => {
      var e;
      t.key === "Escape" && this.mobileOpen && (this.mobileOpen = !1, (e = this.renderRoot.querySelector(".toggle")) == null || e.focus());
    }, this.toggleMobile = () => {
      this.mobileOpen = !this.mobileOpen;
    }, this.handleNavClick = (t) => {
      t.composedPath().some((e) => e instanceof HTMLAnchorElement) && (this.mobileOpen = !1);
    };
  }
  connectedCallback() {
    super.connectedCallback(), document.addEventListener("click", this.handleOutsideClick), this.addEventListener("keydown", this.handleKeydown), this.addEventListener("focusout", this.handleFocusOut);
  }
  disconnectedCallback() {
    super.disconnectedCallback(), document.removeEventListener("click", this.handleOutsideClick), this.removeEventListener("keydown", this.handleKeydown), this.removeEventListener("focusout", this.handleFocusOut);
  }
  render() {
    return l`
      <button
        type="button"
        class="toggle"
        aria-expanded=${this.mobileOpen ? "true" : "false"}
        aria-controls="nav"
        @click=${this.toggleMobile}
      >
        ${this.toggleLabel}
        <svg
          class="toggle-icon"
          viewBox="0 0 48 48"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          ${this.mobileOpen ? q.close : q.menu}
        </svg>
      </button>
      <nav
        id="nav"
        class=${this.mobileOpen ? "open" : ""}
        aria-label=${this.label}
        @click=${this.handleNavClick}
      >
        <slot></slot>
      </nav>
    `;
  }
};
ke.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .toggle {
      display: none;
      align-items: center;
      justify-content: space-between;
      width: 100%;
      gap: var(--vox-space-2);
      padding: var(--vox-space-2) var(--vox-space-3);
      background: none;
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-md);
      color: var(--vox-color-text-1);
      font-family: inherit;
      font-size: 14px;
      font-weight: 600;
      cursor: pointer;
    }

    .toggle:hover {
      border-color: var(--vox-color-brand-1);
      color: var(--vox-color-brand-1);
    }

    .toggle:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .toggle-icon {
      width: 18px;
      height: 18px;
      flex: none;
    }

    nav {
      display: flex;
      flex-direction: column;
      gap: 2px;
    }

    @media (max-width: 768px) {
      .toggle {
        display: flex;
      }

      nav {
        display: none;
        margin-top: var(--vox-space-2);
      }

      nav.open {
        display: flex;
      }
    }
  `;
z([
  n()
], ke.prototype, "label", 2);
z([
  n({ attribute: "toggle-label" })
], ke.prototype, "toggleLabel", 2);
z([
  O()
], ke.prototype, "mobileOpen", 2);
ke = z([
  h("vox-sidenav")
], ke);
let ie = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.open = !1, this.itemsId = `vox-sidenav-group-items-${ie.nextId++}`;
  }
  toggle() {
    this.open = !this.open;
  }
  render() {
    return l`
      <button
        class="trigger"
        aria-expanded=${this.open ? "true" : "false"}
        aria-controls=${this.itemsId}
        @click=${this.toggle}
      >
        ${this.heading}
        <svg class="chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="m9 6 6 6-6 6" />
        </svg>
      </button>
      <div id=${this.itemsId} class="items"><slot></slot></div>
    `;
  }
};
ie.nextId = 0;
ie.styles = [
  Mt,
  d`
      :host {
        display: block;
        font-family: var(--vox-font-family-base);
      }

      .trigger {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--vox-space-2);
        width: 100%;
        padding: var(--vox-space-2) var(--vox-space-3);
        background: none;
        border: none;
        border-radius: var(--vox-radius-sm);
        color: var(--vox-color-text-1);
        font-family: inherit;
        font-size: 14px;
        font-weight: 600;
        text-align: start;
        cursor: pointer;
      }

      .trigger:hover {
        color: var(--vox-color-brand-1);
      }

      .trigger:focus-visible {
        outline: 2px solid var(--vox-color-brand-1);
        outline-offset: -2px;
      }

      .chevron {
        flex: none;
        width: 14px;
        height: 14px;
        transition: transform var(--vox-transition-fast);
      }

      /* Closed, the chevron points the way the text runs; open, it points
         down in both directions, so only the closed state mirrors. */
      :host(:not([open]):dir(rtl)) .chevron {
        transform: scaleX(-1);
      }

      :host([open]) .chevron {
        transform: rotate(90deg);
      }

      .items {
        display: none;
        flex-direction: column;
        gap: 2px;
        padding-inline-start: var(--vox-space-3);
        border-inline-start: 1px solid var(--vox-color-divider);
        margin-inline-start: var(--vox-space-3);
      }

      :host([open]) .items {
        display: flex;
      }
    `
];
z([
  n()
], ie.prototype, "heading", 2);
z([
  n({ type: Boolean, reflect: !0 })
], ie.prototype, "open", 2);
ie = z([
  h("vox-sidenav-group")
], ie);
let Be = class extends u {
  constructor() {
    super(...arguments), this.href = "#", this.current = !1, this.hasIcon = !1;
  }
  handleIconSlotChange(t) {
    const e = t.target;
    this.hasIcon = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <a href=${this.href} aria-current=${this.current ? "page" : "false"}>
        <span class="icon ${this.hasIcon ? "has-icon" : ""}">
          <slot name="icon" @slotchange=${this.handleIconSlotChange}></slot>
        </span>
        <slot></slot>
      </a>
    `;
  }
};
Be.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    a {
      display: flex;
      align-items: center;
      gap: var(--vox-space-2);
      padding: var(--vox-space-2) var(--vox-space-3);
      border-radius: var(--vox-radius-sm);
      color: var(--vox-color-text-2);
      font-size: 14px;
      text-decoration: none;
      transition:
        color var(--vox-transition-fast),
        background-color var(--vox-transition-fast);
    }

    a:hover {
      color: var(--vox-color-text-1);
    }

    a:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: -2px;
    }

    :host([current]) a {
      background-color: var(--vox-color-brand-soft);
      color: var(--vox-color-brand-1);
      font-weight: 600;
    }

    .icon {
      display: flex;
      flex: none;
    }

    .icon:not(.has-icon) {
      display: none;
    }
  `;
z([
  n()
], Be.prototype, "href", 2);
z([
  n({ type: Boolean, reflect: !0 })
], Be.prototype, "current", 2);
Be = z([
  h("vox-sidenav-item")
], Be);
var ps = Object.defineProperty, vs = Object.getOwnPropertyDescriptor, No = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? vs(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && ps(e, r, o), o;
};
let ut = class extends u {
  constructor() {
    super(...arguments), this.label = "Secondary";
  }
  render() {
    return l`
      <nav aria-label=${this.label}>
        <slot></slot>
      </nav>
    `;
  }
};
ut.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    nav {
      display: flex;
      gap: var(--vox-space-1);
      overflow-x: auto;
      border-bottom: 1px solid var(--vox-color-divider);
    }

    ::slotted(a) {
      padding: var(--vox-space-2) var(--vox-space-4);
      margin-bottom: -1px;
      border-bottom: 2px solid transparent;
      color: var(--vox-color-text-2);
      font-size: 14px;
      font-weight: 500;
      text-decoration: none;
      white-space: nowrap;
      transition: color var(--vox-transition-fast);
    }

    ::slotted(a:hover) {
      color: var(--vox-color-text-1);
    }

    ::slotted(a[aria-current='page']) {
      color: var(--vox-color-brand-1);
      font-weight: 600;
      border-bottom-color: var(--vox-color-brand-1);
    }
  `;
No([
  n()
], ut.prototype, "label", 2);
ut = No([
  h("vox-subnav")
], ut);
var us = Object.defineProperty, xs = Object.getOwnPropertyDescriptor, ue = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? xs(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && us(e, r, o), o;
};
let qt = class extends u {
  get tabs() {
    return [...this.querySelectorAll("vox-tab")];
  }
  get panels() {
    return [...this.querySelectorAll("vox-tab-panel")];
  }
  sync() {
    const t = this.tabs;
    t.length > 0 && !t.some((r) => r.selected) && (t[0].selected = !0);
    const e = t.find((r) => r.selected);
    this.panels.forEach((r) => {
      r.active = r.name === (e == null ? void 0 : e.panel);
    });
  }
  handleSelect(t) {
    const e = t.target;
    e.tagName === "VOX-TAB" && (this.tabs.forEach((r) => r.selected = r === e), this.sync(), this.dispatchEvent(
      new CustomEvent("vox-tab-change", {
        detail: { panel: e.panel },
        bubbles: !0,
        composed: !0
      })
    ));
  }
  handleKeydown(t) {
    const e = this.tabs;
    if (t.key === "Home" || t.key === "End") {
      t.preventDefault();
      const p = e[t.key === "Home" ? 0 : e.length - 1];
      p.select(), p.focusTab();
      return;
    }
    const r = Io(this) ? -1 : 1, o = {
      ArrowRight: r,
      ArrowLeft: -r
    }[t.key];
    if (!o) return;
    t.preventDefault();
    const i = e.findIndex((p) => p.selected), a = e[(i + o + e.length) % e.length];
    a.select(), a.focusTab();
  }
  render() {
    return l`
      <div
        class="tablist"
        role="tablist"
        @vox-tab-select=${this.handleSelect}
        @keydown=${this.handleKeydown}
      >
        <slot name="tab" @slotchange=${this.sync}></slot>
      </div>
      <slot @slotchange=${this.sync}></slot>
    `;
  }
};
qt.styles = d`
    :host {
      display: block;
    }

    .tablist {
      display: flex;
      gap: var(--vox-space-1);
      border-bottom: 1px solid var(--vox-color-divider);
    }
  `;
qt = ue([
  h("vox-tabs")
], qt);
let Ue = class extends u {
  constructor() {
    super(...arguments), this.panel = "", this.selected = !1;
  }
  select() {
    this.dispatchEvent(
      new CustomEvent("vox-tab-select", { bubbles: !0, composed: !0 })
    );
  }
  focusTab() {
    var t;
    (t = this.renderRoot.querySelector(".tab")) == null || t.focus();
  }
  render() {
    return l`
      <button
        id="tab-${this.panel}"
        class="tab"
        role="tab"
        aria-selected=${this.selected ? "true" : "false"}
        aria-controls="panel-${this.panel}"
        tabindex=${this.selected ? "0" : "-1"}
        @click=${this.select}
      >
        <slot></slot>
      </button>
    `;
  }
};
Ue.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .tab {
      padding: var(--vox-space-2) var(--vox-space-4);
      margin-bottom: -1px;
      background: none;
      border: none;
      border-bottom: 2px solid transparent;
      color: var(--vox-color-text-2);
      font-family: inherit;
      font-size: 14px;
      font-weight: 600;
      cursor: pointer;
      transition: color var(--vox-transition-fast);
    }

    .tab:hover {
      color: var(--vox-color-text-1);
    }

    .tab:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: -2px;
      border-radius: var(--vox-radius-sm);
    }

    :host([selected]) .tab {
      color: var(--vox-color-brand-1);
      border-bottom-color: var(--vox-color-brand-1);
    }
  `;
ue([
  n()
], Ue.prototype, "panel", 2);
ue([
  n({ type: Boolean, reflect: !0 })
], Ue.prototype, "selected", 2);
Ue = ue([
  h("vox-tab")
], Ue);
let Ze = class extends u {
  constructor() {
    super(...arguments), this.name = "", this.active = !1;
  }
  render() {
    return l`
      <div
        id="panel-${this.name}"
        role="tabpanel"
        aria-labelledby="tab-${this.name}"
        tabindex="0"
      >
        <slot></slot>
      </div>
    `;
  }
};
Ze.styles = d`
    :host {
      display: none;
      font-family: var(--vox-font-family-base);
      font-size: 14px;
      line-height: 1.7;
      color: var(--vox-color-text-2);
      padding: var(--vox-space-4) 0;
    }

    :host([active]) {
      display: block;
    }

    div:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
      border-radius: var(--vox-radius-sm);
    }
  `;
ue([
  n()
], Ze.prototype, "name", 2);
ue([
  n({ type: Boolean, reflect: !0 })
], Ze.prototype, "active", 2);
Ze = ue([
  h("vox-tab-panel")
], Ze);
var fs = Object.defineProperty, gs = Object.getOwnPropertyDescriptor, st = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? gs(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && fs(e, r, o), o;
};
let xt = class extends u {
  constructor() {
    super(...arguments), this.heading = "On this page";
  }
  render() {
    return l`
      <div class="heading" id="vox-toc-heading">${this.heading}</div>
      <nav aria-labelledby="vox-toc-heading">
        <slot></slot>
      </nav>
    `;
  }
};
xt.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .heading {
      margin: 0 0 var(--vox-space-2);
      padding-inline-start: var(--vox-space-3);
      font-size: 13px;
      font-weight: 600;
      color: var(--vox-color-text-1);
    }

    nav {
      display: flex;
      flex-direction: column;
      gap: 1px;
      border-inline-start: 1px solid var(--vox-color-divider);
    }
  `;
st([
  n()
], xt.prototype, "heading", 2);
xt = st([
  h("vox-toc")
], xt);
let Fe = class extends u {
  constructor() {
    super(...arguments), this.href = "#", this.current = !1, this.hasChildren = !1;
  }
  handleChildrenSlotChange(t) {
    const e = t.target;
    this.hasChildren = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <a href=${this.href} aria-current=${this.current ? "true" : "false"}>
        <slot></slot>
      </a>
      <div class="children ${this.hasChildren ? "has-children" : ""}">
        <slot name="children" @slotchange=${this.handleChildrenSlotChange}></slot>
      </div>
    `;
  }
};
Fe.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    a {
      display: block;
      margin-inline-start: -1px;
      padding: var(--vox-space-1) var(--vox-space-3);
      border-inline-start: 2px solid transparent;
      color: var(--vox-color-text-2);
      font-size: 13px;
      line-height: 1.5;
      text-decoration: none;
      transition:
        color var(--vox-transition-fast),
        border-color var(--vox-transition-fast);
    }

    a:hover {
      color: var(--vox-color-text-1);
    }

    a:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: -2px;
    }

    :host([current]) a {
      border-inline-start-color: var(--vox-color-brand-1);
      color: var(--vox-color-brand-1);
      font-weight: 600;
    }

    .children {
      display: flex;
      flex-direction: column;
      gap: 1px;
      padding-inline-start: var(--vox-space-3);
    }

    .children:not(.has-children) {
      display: none;
    }
  `;
st([
  n()
], Fe.prototype, "href", 2);
st([
  n({ type: Boolean, reflect: !0 })
], Fe.prototype, "current", 2);
Fe = st([
  h("vox-toc-item")
], Fe);
var bs = Object.defineProperty, ms = Object.getOwnPropertyDescriptor, Ee = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? ms(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && bs(e, r, o), o;
};
let B = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.open = !1, this.closeLabel = "Close dialog", this.lightDismiss = !1, this.hasFooter = !1;
  }
  show() {
    this.open = !0;
  }
  close() {
    this.open = !1;
  }
  updated() {
    this.open && !this.dialogEl.open ? this.dialogEl.showModal() : !this.open && this.dialogEl.open && this.dialogEl.close();
  }
  handleNativeClose() {
    this.open = !1, this.dispatchEvent(
      new CustomEvent("vox-close", { bubbles: !0, composed: !0 })
    );
  }
  handleClick(t) {
    this.lightDismiss && t.target === this.dialogEl && this.close();
  }
  handleFooterSlotChange(t) {
    const e = t.target;
    this.hasFooter = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <dialog
        aria-labelledby=${this.heading ? "heading" : v}
        @close=${this.handleNativeClose}
        @click=${this.handleClick}
      >
        <div class="header">
          <h2 class="heading" id="heading">${this.heading}</h2>
          <button class="close" aria-label=${this.closeLabel} @click=${this.close}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
        <div class="body"><slot></slot></div>
        <div class="footer ${this.hasFooter ? "has-content" : ""}">
          <slot name="footer" @slotchange=${this.handleFooterSlotChange}></slot>
        </div>
      </dialog>
    `;
  }
};
B.styles = d`
    dialog {
      box-sizing: border-box;
      width: min(90vw, 480px);
      padding: 0;
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-lg);
      background-color: var(--vox-color-bg-elv);
      color: var(--vox-color-text-1);
      font-family: var(--vox-font-family-base);
      box-shadow: var(--vox-shadow-2);
    }

    dialog::backdrop {
      background-color: rgba(0, 0, 0, 0.5);
    }

    .header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: var(--vox-space-3);
      padding: var(--vox-space-4) var(--vox-space-6);
      border-bottom: 1px solid var(--vox-color-divider);
    }

    .heading {
      margin: 0;
      font-size: 16px;
      font-weight: 600;
    }

    .close {
      display: flex;
      align-items: center;
      justify-content: center;
      width: 28px;
      height: 28px;
      padding: 0;
      background: none;
      border: none;
      border-radius: var(--vox-radius-sm);
      color: var(--vox-color-text-2);
      cursor: pointer;
    }

    .close:hover {
      color: var(--vox-color-text-1);
      background-color: var(--vox-color-bg-soft);
    }

    .close:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
    }

    .close svg {
      width: 16px;
      height: 16px;
    }

    .body {
      padding: var(--vox-space-6);
      font-size: 14px;
      line-height: 1.7;
      color: var(--vox-color-text-2);
    }

    .footer {
      display: flex;
      justify-content: flex-end;
      gap: var(--vox-space-3);
      padding: var(--vox-space-4) var(--vox-space-6);
      border-top: 1px solid var(--vox-color-divider);
    }

    .footer:not(.has-content) {
      display: none;
    }

    ::slotted(p:first-child) {
      margin-top: 0;
    }

    ::slotted(p:last-child) {
      margin-bottom: 0;
    }
  `;
Ee([
  n()
], B.prototype, "heading", 2);
Ee([
  n({ type: Boolean })
], B.prototype, "open", 2);
Ee([
  n({ attribute: "close-label" })
], B.prototype, "closeLabel", 2);
Ee([
  n({ type: Boolean, attribute: "light-dismiss" })
], B.prototype, "lightDismiss", 2);
Ee([
  Ae("dialog")
], B.prototype, "dialogEl", 2);
B = Ee([
  h("vox-dialog")
], B);
var ys = Object.defineProperty, ws = Object.getOwnPropertyDescriptor, to = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? ws(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && ys(e, r, o), o;
};
let ae = class extends u {
  constructor() {
    super(...arguments), this.summary = "Show details", this.open = !1, this.panelId = `vox-disclosure-panel-${ae.nextId++}`;
  }
  toggle() {
    this.open = !this.open, this.dispatchEvent(
      new CustomEvent("vox-toggle", { bubbles: !0, composed: !0 })
    );
  }
  render() {
    return l`
      <button
        class="trigger"
        aria-expanded=${this.open ? "true" : "false"}
        aria-controls=${this.panelId}
        @click=${this.toggle}
      >
        <svg class="chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="m9 6 6 6-6 6" />
        </svg>
        ${this.summary}
      </button>
      <div id=${this.panelId} class="panel" ?hidden=${!this.open}>
        <slot></slot>
      </div>
    `;
  }
};
ae.nextId = 0;
ae.styles = [
  Mt,
  d`
      :host {
        display: block;
        font-family: var(--vox-font-family-base);
      }

      .trigger {
        display: inline-flex;
        align-items: center;
        gap: var(--vox-space-2);
        padding: 0;
        background: none;
        border: none;
        color: var(--vox-color-brand-1);
        font-family: inherit;
        font-size: 14px;
        font-weight: 600;
        cursor: pointer;
      }

      .trigger:hover {
        color: var(--vox-color-brand-2);
        text-decoration: underline;
      }

      .trigger:focus-visible {
        outline: 2px solid var(--vox-color-brand-1);
        outline-offset: 2px;
        border-radius: var(--vox-radius-sm);
      }

      .chevron {
        width: 14px;
        height: 14px;
        transition: transform var(--vox-transition-fast);
      }

      /* Closed, the chevron points the way the text runs; open, it points
         down in both directions, so only the closed state mirrors. */
      :host(:not([open]):dir(rtl)) .chevron {
        transform: scaleX(-1);
      }

      :host([open]) .chevron {
        transform: rotate(90deg);
      }

      .panel {
        margin-top: var(--vox-space-3);
        font-size: 14px;
        line-height: 1.7;
        color: var(--vox-color-text-2);
      }

      .panel[hidden] {
        display: none;
      }
    `
];
to([
  n()
], ae.prototype, "summary", 2);
to([
  n({ type: Boolean, reflect: !0 })
], ae.prototype, "open", 2);
ae = to([
  h("vox-disclosure")
], ae);
var $s = Object.defineProperty, _s = Object.getOwnPropertyDescriptor, oo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? _s(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && $s(e, r, o), o;
};
let Ke = class extends u {
  constructor() {
    super(...arguments), this.label = "Menu", this.open = !1, this.handleOutsideClick = (t) => {
      this.open && !t.composedPath().includes(this) && (this.open = !1);
    }, this.handleFocusOut = (t) => {
      const e = t.relatedTarget;
      this.open && !(e && this.contains(e)) && (this.open = !1);
    }, this.handleKeydown = (t) => {
      var e;
      if (t.key === "Escape" && this.open) {
        this.open = !1, (e = this.renderRoot.querySelector(".trigger")) == null || e.focus();
        return;
      }
      if (t.key === "ArrowDown" || t.key === "ArrowUp") {
        t.preventDefault();
        const r = t.key === "ArrowDown" ? 1 : -1;
        if (!this.open) {
          this.open = !0, this.updateComplete.then(
            () => this.focusItem(t.key === "ArrowDown" ? 0 : -1)
          );
          return;
        }
        const o = [...this.querySelectorAll("a, button")].indexOf(document.activeElement);
        this.focusItem(Math.max(o, 0) + r);
      }
    };
  }
  connectedCallback() {
    super.connectedCallback(), document.addEventListener("click", this.handleOutsideClick), this.addEventListener("keydown", this.handleKeydown), this.addEventListener("focusout", this.handleFocusOut);
  }
  disconnectedCallback() {
    super.disconnectedCallback(), document.removeEventListener("click", this.handleOutsideClick), this.removeEventListener("keydown", this.handleKeydown), this.removeEventListener("focusout", this.handleFocusOut);
  }
  focusItem(t) {
    const e = [...this.querySelectorAll("a, button")];
    e.length !== 0 && e[(t + e.length) % e.length].focus();
  }
  toggle() {
    this.open = !this.open, this.open && this.updateComplete.then(() => this.focusItem(0));
  }
  render() {
    return l`
      <button
        class="trigger"
        aria-expanded=${this.open ? "true" : "false"}
        aria-haspopup="true"
        aria-controls="menu"
        @click=${this.toggle}
      >
        ${this.label}
        <svg class="chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="m6 9 6 6 6-6" />
        </svg>
      </button>
      <div id="menu" class="menu">
        <slot @click=${() => this.open = !1}></slot>
      </div>
    `;
  }
};
Ke.styles = d`
    :host {
      position: relative;
      display: inline-block;
      /* Without this, a flex/grid container's default stretch alignment
         grows the host to fill the cross axis while the trigger button
         inside stays content-sized — and since the menu's "top: 100%" is
         measured against the host's own box, it then opens far below the
         trigger instead of right under it. */
      align-self: flex-start;
      font-family: var(--vox-font-family-base);
    }

    .trigger {
      display: inline-flex;
      align-items: center;
      gap: var(--vox-space-2);
      padding: 0 var(--vox-space-4);
      height: 38px;
      background-color: var(--vox-color-bg-soft);
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-md);
      color: var(--vox-color-text-1);
      font-family: inherit;
      font-size: 14px;
      font-weight: 600;
      cursor: pointer;
      transition:
        border-color var(--vox-transition-fast),
        color var(--vox-transition-fast);
    }

    .trigger:hover {
      border-color: var(--vox-color-brand-1);
      color: var(--vox-color-brand-1);
    }

    .trigger:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .chevron {
      width: 14px;
      height: 14px;
      transition: transform var(--vox-transition-fast);
    }

    :host([open]) .chevron {
      transform: rotate(180deg);
    }

    .menu {
      position: absolute;
      top: calc(100% + 4px);
      inset-inline-start: 0;
      z-index: 10;
      min-width: max(100%, 180px);
      display: none;
      flex-direction: column;
      padding: var(--vox-space-2);
      background-color: var(--vox-color-bg-elv);
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-md);
      box-shadow: var(--vox-shadow-2);
    }

    :host([open]) .menu {
      display: flex;
    }

    ::slotted(a),
    ::slotted(button) {
      display: block;
      width: 100%;
      box-sizing: border-box;
      padding: var(--vox-space-2) var(--vox-space-3);
      background: none;
      border: none;
      border-radius: var(--vox-radius-sm);
      color: var(--vox-color-text-1);
      font-family: inherit;
      font-size: 14px;
      text-align: start;
      text-decoration: none;
      cursor: pointer;
      white-space: nowrap;
    }

    ::slotted(a:hover),
    ::slotted(button:hover),
    ::slotted(a:focus-visible),
    ::slotted(button:focus-visible) {
      background-color: var(--vox-color-brand-soft);
      color: var(--vox-color-brand-1);
      outline: none;
    }

    ::slotted(hr) {
      width: 100%;
      margin: var(--vox-space-1) 0;
      border: none;
      border-top: 1px solid var(--vox-color-divider);
    }
  `;
oo([
  n()
], Ke.prototype, "label", 2);
oo([
  n({ type: Boolean, reflect: !0 })
], Ke.prototype, "open", 2);
Ke = oo([
  h("vox-dropdown")
], Ke);
var Cs = Object.defineProperty, ks = Object.getOwnPropertyDescriptor, St = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? ks(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Cs(e, r, o), o;
};
let Oe = class extends u {
  constructor() {
    super(...arguments), this.placement = "bottom-end", this.open = !1, this.handleOutsideClick = (t) => {
      this.open && !t.composedPath().includes(this) && this.close();
    }, this.handleKeydown = (t) => {
      var e;
      if (t.key === "Escape" && this.open) {
        this.close(), (e = this.renderRoot.querySelector(".trigger")) == null || e.focus();
        return;
      }
      if ((t.key === "ArrowDown" || t.key === "ArrowUp") && this.open) {
        t.preventDefault();
        const r = [...this.querySelectorAll("a, button")].filter(
          (p) => p.slot !== "trigger"
        );
        if (r.length === 0) return;
        const s = document.activeElement, o = r.indexOf(s), i = t.key === "ArrowDown" ? 1 : -1;
        r[(Math.max(o, 0) + i + r.length) % r.length].focus();
      }
    };
  }
  connectedCallback() {
    super.connectedCallback(), document.addEventListener("click", this.handleOutsideClick), this.addEventListener("keydown", this.handleKeydown);
  }
  disconnectedCallback() {
    super.disconnectedCallback(), document.removeEventListener("click", this.handleOutsideClick), this.removeEventListener("keydown", this.handleKeydown);
  }
  toggle() {
    this.open ? this.close() : this.open = !0;
  }
  close() {
    this.open && (this.open = !1, this.dispatchEvent(new CustomEvent("vox-close", { bubbles: !0, composed: !0 })));
  }
  render() {
    return l`
      <button
        class="trigger"
        aria-expanded=${this.open ? "true" : "false"}
        aria-haspopup="true"
        aria-label=${this.label ?? v}
        @click=${this.toggle}
      >
        <slot name="trigger"></slot>
      </button>
      <div class="menu" role="menu">
        <slot @click=${() => this.close()}></slot>
      </div>
    `;
  }
};
Oe.styles = d`
    :host {
      position: relative;
      display: inline-block;
      /* Without this, a flex/grid container's default stretch alignment
         grows the host to fill the cross axis (e.g. a tall sibling, or a
         container given a min-height for layout purposes) while the
         trigger button inside stays content-sized — and since the menu's
         "top: 100%" is measured against the host's own box, it then opens
         far below the trigger instead of right under it. */
      align-self: flex-start;
      font-family: var(--vox-font-family-base);
    }

    .trigger {
      display: inline-flex;
      align-items: center;
      background: none;
      border: none;
      padding: 0;
      border-radius: var(--vox-radius-md);
      color: inherit;
      font: inherit;
      cursor: pointer;
    }

    .trigger:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .menu {
      position: absolute;
      top: calc(100% + 4px);
      z-index: 10;
      min-width: 180px;
      display: none;
      flex-direction: column;
      padding: var(--vox-space-2);
      background-color: var(--vox-color-bg-elv);
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-md);
      box-shadow: var(--vox-shadow-2);
    }

    :host([placement='bottom-start']) .menu {
      inset-inline-start: 0;
    }

    :host([placement='bottom-end']) .menu {
      inset-inline-end: 0;
    }

    :host([open]) .menu {
      display: flex;
    }

    ::slotted(a),
    ::slotted(button) {
      display: block;
      width: 100%;
      box-sizing: border-box;
      padding: var(--vox-space-2) var(--vox-space-3);
      background: none;
      border: none;
      border-radius: var(--vox-radius-sm);
      color: var(--vox-color-text-1);
      font-family: inherit;
      font-size: 14px;
      text-align: start;
      text-decoration: none;
      cursor: pointer;
      white-space: nowrap;
    }

    ::slotted(a:hover),
    ::slotted(button:hover),
    ::slotted(a:focus-visible),
    ::slotted(button:focus-visible) {
      background-color: var(--vox-color-brand-soft);
      color: var(--vox-color-brand-1);
      outline: none;
    }

    ::slotted(hr) {
      width: 100%;
      margin: var(--vox-space-1) 0;
      border: none;
      border-top: 1px solid var(--vox-color-divider);
    }
  `;
St([
  n()
], Oe.prototype, "label", 2);
St([
  n({ reflect: !0 })
], Oe.prototype, "placement", 2);
St([
  n({ type: Boolean, reflect: !0 })
], Oe.prototype, "open", 2);
Oe = St([
  h("vox-menu")
], Oe);
var Os = Object.defineProperty, Ms = Object.getOwnPropertyDescriptor, it = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ms(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Os(e, r, o), o;
};
let ft = class extends u {
  constructor() {
    super(...arguments), this.single = !1;
  }
  handleToggle(t) {
    if (!this.single) return;
    const e = t.target;
    e.open && this.querySelectorAll("vox-accordion-item").forEach(
      (r) => {
        r !== e && (r.open = !1);
      }
    );
  }
  render() {
    return l`<slot @vox-toggle=${this.handleToggle}></slot>`;
  }
};
ft.styles = d`
    :host {
      display: block;
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-md);
      overflow: hidden;
    }

    ::slotted(vox-accordion-item:not(:first-child)) {
      border-top: 1px solid var(--vox-color-divider);
    }
  `;
it([
  n({ type: Boolean })
], ft.prototype, "single", 2);
ft = it([
  h("vox-accordion")
], ft);
let ne = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.open = !1, this.panelId = `vox-accordion-panel-${ne.nextId++}`;
  }
  toggle() {
    this.open = !this.open, this.dispatchEvent(
      new CustomEvent("vox-toggle", { bubbles: !0, composed: !0 })
    );
  }
  render() {
    return l`
      <h3 style="margin:0">
        <button
          class="trigger"
          aria-expanded=${this.open ? "true" : "false"}
          aria-controls=${this.panelId}
          @click=${this.toggle}
        >
          ${this.heading}
          <svg class="chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="m6 9 6 6 6-6" />
          </svg>
        </button>
      </h3>
      <div id=${this.panelId} class="panel" ?hidden=${!this.open}>
        <slot></slot>
      </div>
    `;
  }
};
ne.nextId = 0;
ne.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .trigger {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: var(--vox-space-3);
      width: 100%;
      padding: var(--vox-space-4);
      background: none;
      border: none;
      color: var(--vox-color-text-1);
      font-family: inherit;
      font-size: 15px;
      font-weight: 600;
      text-align: start;
      cursor: pointer;
    }

    .trigger:hover {
      color: var(--vox-color-brand-1);
    }

    .trigger:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: -2px;
    }

    .chevron {
      flex: none;
      width: 16px;
      height: 16px;
      transition: transform var(--vox-transition-fast);
    }

    :host([open]) .chevron {
      transform: rotate(180deg);
    }

    .panel {
      padding: 0 var(--vox-space-4) var(--vox-space-4);
      font-size: 14px;
      line-height: 1.7;
      color: var(--vox-color-text-2);
    }

    .panel[hidden] {
      display: none;
    }

    ::slotted(p:first-child) {
      margin-top: 0;
    }

    ::slotted(p:last-child) {
      margin-bottom: 0;
    }
  `;
it([
  n()
], ne.prototype, "heading", 2);
it([
  n({ type: Boolean, reflect: !0 })
], ne.prototype, "open", 2);
ne = it([
  h("vox-accordion-item")
], ne);
var Ls = Object.defineProperty, As = Object.getOwnPropertyDescriptor, Se = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? As(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Ls(e, r, o), o;
};
const Ps = {
  info: "info",
  success: "check-circle",
  warning: "warning",
  danger: "x-circle"
};
let U = class extends u {
  constructor() {
    super(...arguments), this.variant = "info", this.heading = "", this.dismissible = !1, this.open = !0, this.dismissLabel = "Dismiss";
  }
  dismiss() {
    this.open = !1, this.dispatchEvent(
      new CustomEvent("vox-dismiss", { bubbles: !0, composed: !0 })
    );
  }
  render() {
    const t = this.variant === "danger" || this.variant === "warning";
    return l`
      <div
        class="alert ${this.variant}"
        role=${t ? "alert" : "status"}
      >
        <svg
          class="icon"
          viewBox="0 0 48 48"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          ${q[Ps[this.variant]]}
        </svg>
        <div class="body">
          ${this.heading ? l`<p class="heading">${this.heading}</p>` : v}
          <slot></slot>
        </div>
        ${this.dismissible ? l`
              <button class="close" aria-label=${this.dismissLabel} @click=${this.dismiss}>
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true">
                  <path d="M18 6 6 18M6 6l12 12" />
                </svg>
              </button>
            ` : v}
      </div>
    `;
  }
};
U.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    :host(:not([open])) {
      display: none;
    }

    .alert {
      display: flex;
      gap: var(--vox-space-3);
      align-items: flex-start;
      padding: var(--vox-space-4);
      border-radius: var(--vox-radius-md);
      border-inline-start: 4px solid;
      font-size: 14px;
      line-height: 1.6;
      color: var(--vox-color-text-1);
    }

    .body {
      flex: 1 1 auto;
    }

    .icon {
      flex: none;
      width: 20px;
      height: 20px;
      margin-top: 1px;
    }

    .heading {
      margin: 0 0 var(--vox-space-1);
      font-size: 14px;
      font-weight: 600;
    }

    .info {
      background-color: var(--vox-color-info-soft);
      border-color: var(--vox-color-info-1);
    }
    .info .heading {
      color: var(--vox-color-info-1);
    }
    .info .icon {
      color: var(--vox-color-info-1);
    }

    .success {
      background-color: var(--vox-color-tip-soft);
      border-color: var(--vox-color-tip-1);
    }
    .success .heading {
      color: var(--vox-color-tip-1);
    }
    .success .icon {
      color: var(--vox-color-tip-1);
    }

    .warning {
      background-color: var(--vox-color-warning-soft);
      border-color: var(--vox-color-warning-1);
    }
    .warning .heading {
      color: var(--vox-color-warning-1);
    }
    .warning .icon {
      color: var(--vox-color-warning-1);
    }

    .danger {
      background-color: var(--vox-color-danger-soft);
      border-color: var(--vox-color-danger-1);
    }
    .danger .heading {
      color: var(--vox-color-danger-1);
    }
    .danger .icon {
      color: var(--vox-color-danger-1);
    }

    .close {
      flex: none;
      display: flex;
      align-items: center;
      justify-content: center;
      width: 24px;
      height: 24px;
      padding: 0;
      background: none;
      border: none;
      border-radius: var(--vox-radius-sm);
      color: var(--vox-color-text-2);
      cursor: pointer;
    }

    .close:hover {
      color: var(--vox-color-text-1);
    }

    .close:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
    }

    .close svg {
      width: 14px;
      height: 14px;
    }

    ::slotted(p:first-child) {
      margin-top: 0;
    }

    ::slotted(p:last-child) {
      margin-bottom: 0;
    }
  `;
Se([
  n()
], U.prototype, "variant", 2);
Se([
  n()
], U.prototype, "heading", 2);
Se([
  n({ type: Boolean })
], U.prototype, "dismissible", 2);
Se([
  n({ type: Boolean, reflect: !0 })
], U.prototype, "open", 2);
Se([
  n({ attribute: "dismiss-label" })
], U.prototype, "dismissLabel", 2);
U = Se([
  h("vox-alert")
], U);
var Es = Object.defineProperty, Ss = Object.getOwnPropertyDescriptor, Bo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ss(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Es(e, r, o), o;
};
let gt = class extends u {
  constructor() {
    super(...arguments), this.variant = "brand";
  }
  render() {
    return l`<span class="badge ${this.variant}"><slot></slot></span>`;
  }
};
gt.styles = d`
    :host {
      display: inline-block;
    }

    .badge {
      display: inline-flex;
      align-items: center;
      padding: 2px 10px;
      border-radius: var(--vox-radius-full);
      font-family: var(--vox-font-family-base);
      font-size: 12px;
      font-weight: 600;
      line-height: 1.6;
      white-space: nowrap;
    }

    .brand {
      background-color: var(--vox-color-brand-soft);
      color: var(--vox-color-brand-1);
    }

    .accent {
      background-color: var(--vox-color-accent-soft);
      color: var(--vox-color-accent-1);
    }

    .tip {
      background-color: var(--vox-color-tip-soft);
      color: var(--vox-color-tip-1);
    }

    .warning {
      background-color: var(--vox-color-warning-soft);
      color: var(--vox-color-warning-1);
    }

    .danger {
      background-color: var(--vox-color-danger-soft);
      color: var(--vox-color-danger-1);
    }

    .neutral {
      background-color: var(--vox-color-bg-soft);
      color: var(--vox-color-text-2);
    }
  `;
Bo([
  n()
], gt.prototype, "variant", 2);
gt = Bo([
  h("vox-badge")
], gt);
var zs = Object.defineProperty, js = Object.getOwnPropertyDescriptor, ro = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? js(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && zs(e, r, o), o;
};
let We = class extends u {
  constructor() {
    super(...arguments), this.date = "";
  }
  render() {
    const t = /* @__PURE__ */ new Date(`${this.date}T00:00:00`), e = !Number.isNaN(t.getTime()), r = e ? t.toLocaleString(this.locale, { month: "short" }) : "—", s = e ? t.getDate() : "–";
    return l`
      <time class="tile" datetime=${this.date}>
        <span class="month">${r}</span>
        <span class="day">${s}</span>
      </time>
    `;
  }
};
We.styles = d`
    :host {
      display: inline-block;
      font-family: var(--vox-font-family-base);
    }

    .tile {
      display: flex;
      flex-direction: column;
      align-items: center;
      min-width: 56px;
      border: 1px solid var(--vox-color-divider);
      border-radius: var(--vox-radius-md);
      overflow: hidden;
      background-color: var(--vox-color-bg-elv);
    }

    .month {
      align-self: stretch;
      padding: 2px var(--vox-space-2);
      background-color: var(--vox-color-accent-3);
      color: var(--vox-color-text-inverse);
      font-size: 11px;
      font-weight: 700;
      letter-spacing: 0.08em;
      text-transform: uppercase;
      text-align: center;
    }

    .day {
      padding: var(--vox-space-1) var(--vox-space-2);
      font-size: 24px;
      font-weight: 700;
      color: var(--vox-color-text-1);
    }
  `;
ro([
  n()
], We.prototype, "date", 2);
ro([
  n()
], We.prototype, "locale", 2);
We = ro([
  h("vox-calendar-tile")
], We);
var Vs = Object.defineProperty, Ds = Object.getOwnPropertyDescriptor, so = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ds(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Vs(e, r, o), o;
};
const Ts = {
  info: "Info",
  tip: "Tip",
  warning: "Warning",
  danger: "Danger"
}, Hs = {
  info: "info",
  tip: "check-circle",
  warning: "warning",
  danger: "x-circle"
};
let Xe = class extends u {
  constructor() {
    super(...arguments), this.variant = "info";
  }
  render() {
    return l`
      <div class="callout ${this.variant}" role="note">
        <svg
          class="icon"
          viewBox="0 0 48 48"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          ${q[Hs[this.variant]]}
        </svg>
        <div class="content">
          <p class="heading">${this.heading ?? Ts[this.variant]}</p>
          <slot></slot>
        </div>
      </div>
    `;
  }
};
Xe.styles = d`
    :host {
      display: block;
    }

    .callout {
      display: flex;
      gap: var(--vox-space-3);
      align-items: flex-start;
      border-radius: var(--vox-radius-md);
      padding: var(--vox-space-4);
      font-family: var(--vox-font-family-base);
      font-size: 14px;
      line-height: 1.7;
      color: var(--vox-color-text-2);
    }

    .icon {
      flex: none;
      width: 18px;
      height: 18px;
      margin-top: 2px;
    }

    .content {
      flex: 1 1 auto;
      min-width: 0;
    }

    .heading {
      margin: 0 0 var(--vox-space-2);
      font-size: 14px;
      font-weight: 600;
    }

    .info {
      background-color: var(--vox-color-info-soft);
    }
    .info .heading {
      color: var(--vox-color-info-1);
    }
    .info .icon {
      color: var(--vox-color-info-1);
    }

    .tip {
      background-color: var(--vox-color-tip-soft);
    }
    .tip .heading {
      color: var(--vox-color-tip-1);
    }
    .tip .icon {
      color: var(--vox-color-tip-1);
    }

    .warning {
      background-color: var(--vox-color-warning-soft);
    }
    .warning .heading {
      color: var(--vox-color-warning-1);
    }
    .warning .icon {
      color: var(--vox-color-warning-1);
    }

    .danger {
      background-color: var(--vox-color-danger-soft);
    }
    .danger .heading {
      color: var(--vox-color-danger-1);
    }
    .danger .icon {
      color: var(--vox-color-danger-1);
    }

    ::slotted(p:first-child) {
      margin-top: 0;
    }

    ::slotted(p:last-child) {
      margin-bottom: 0;
    }
  `;
so([
  n()
], Xe.prototype, "variant", 2);
so([
  n()
], Xe.prototype, "heading", 2);
Xe = so([
  h("vox-callout")
], Xe);
var Is = Object.defineProperty, Rs = Object.getOwnPropertyDescriptor, zt = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Rs(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Is(e, r, o), o;
};
let Me = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.hasIcon = !1, this.hasBadge = !1, this.hasFooter = !1;
  }
  handleIconSlotChange(t) {
    const e = t.target;
    this.hasIcon = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  handleBadgeSlotChange(t) {
    const e = t.target;
    this.hasBadge = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  handleFooterSlotChange(t) {
    const e = t.target;
    this.hasFooter = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    const t = l`
      <div class="badge ${this.hasBadge ? "has-badge" : ""}">
        <slot name="badge" @slotchange=${this.handleBadgeSlotChange}></slot>
      </div>
      <div class="icon ${this.hasIcon ? "has-icon" : ""}" aria-hidden="true">
        <slot name="icon" @slotchange=${this.handleIconSlotChange}></slot>
      </div>
      <h3 class="heading">${this.heading}</h3>
      <div class="body"><slot></slot></div>
      <div class="footer ${this.hasFooter ? "has-footer" : ""}">
        <slot name="footer" @slotchange=${this.handleFooterSlotChange}></slot>
      </div>
    `;
    return this.href !== void 0 ? l`<a class="card" href=${this.href} target=${this.target ?? v}>${t}</a>` : l`<div class="card">${t}</div>`;
  }
};
Me.styles = d`
    :host {
      display: block;
    }

    .card {
      position: relative;
      display: flex;
      flex-direction: column;
      height: 100%;
      box-sizing: border-box;
      background-color: var(--vox-color-bg-soft);
      border: 1px solid var(--vox-color-bg-soft);
      border-radius: var(--vox-radius-lg);
      padding: var(--vox-space-6);
      font-family: var(--vox-font-family-base);
      /* Slotted content (e.g. an icon using stroke="currentColor")
         inherits from this element's position in the flat tree — when
         rendered as an <a>, that means the browser's default link color
         without this, since nothing else in .card sets one. */
      color: var(--vox-color-text-1);
      text-decoration: none;
      transition: border-color var(--vox-transition-base);
    }

    .badge {
      position: absolute;
      top: var(--vox-space-6);
      inset-inline-end: var(--vox-space-6);
    }

    .badge:not(.has-badge) {
      display: none;
    }

    a.card:hover,
    a.card:focus-visible {
      border-color: var(--vox-color-brand-1);
    }

    a.card:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .icon {
      display: flex;
      align-items: center;
      justify-content: center;
      width: 48px;
      height: 48px;
      margin-bottom: var(--vox-space-4);
      background-color: var(--vox-color-bg-elv);
      border-radius: var(--vox-radius-md);
      font-size: 24px;
    }

    .icon:not(.has-icon) {
      display: none;
    }

    .heading {
      margin: 0;
      font-size: 16px;
      font-weight: 600;
      line-height: 1.5;
      color: var(--vox-color-text-1);
    }

    .body {
      margin-top: var(--vox-space-2);
      font-size: 14px;
      line-height: 1.6;
      color: var(--vox-color-text-2);
    }

    .footer {
      margin-top: auto;
      padding-top: var(--vox-space-4);
    }

    .footer:not(.has-footer) {
      display: none;
    }
  `;
zt([
  n()
], Me.prototype, "heading", 2);
zt([
  n()
], Me.prototype, "href", 2);
zt([
  n()
], Me.prototype, "target", 2);
Me = zt([
  h("vox-card")
], Me);
function io(t, e) {
  let r = e;
  for (; r < t.length && (t[r] === " " || t[r] === "	"); ) r++;
  return r;
}
function xe(t, e, { caseInsensitive: r = !1 } = {}) {
  return {
    re: t,
    type: (s, o, i) => e.has(r ? s.toLowerCase() : s) ? "keyword" : o[io(o, i)] === "(" ? "function" : "plain"
  };
}
function Nt(t) {
  return {
    re: t,
    type: (e, r, s) => r[io(r, s)] === ":" ? "property" : "string"
  };
}
const at = /-?\b\d+\.?\d*(?:[eE][+-]?\d+)?\b/y, G = /"(?:\\.|[^"\\])*"/y, fe = /'(?:\\.|[^'\\])*'/y, nt = /#.*/y, qs = /\/\/.*/y, Uo = /\/\*[\s\S]*?\*\//y;
function Mo(t, e, r) {
  const s = t[t.length - 1];
  s && s.type === e ? s.text += r : t.push({ type: e, text: r });
}
function Ns(t, e) {
  const r = [];
  let s = 0;
  for (; s < t.length; ) {
    let o = !1;
    for (const i of e) {
      i.re.lastIndex = s;
      const a = i.re.exec(t);
      if (a && a.index === s && a[0].length > 0) {
        const p = a[0], x = typeof i.type == "function" ? i.type(p, t, s + p.length) : i.type;
        Mo(r, x, p), s += p.length, o = !0;
        break;
      }
    }
    o || (Mo(r, "plain", t[s]), s++);
  }
  return r;
}
const Bs = /* @__PURE__ */ new Set([
  "if",
  "then",
  "elif",
  "else",
  "fi",
  "for",
  "while",
  "until",
  "do",
  "done",
  "case",
  "esac",
  "in",
  "function",
  "select",
  "time",
  "return",
  "exit",
  "break",
  "continue",
  "local",
  "export",
  "readonly",
  "declare",
  "unset",
  "shift",
  "eval",
  "exec",
  "trap",
  "set",
  "source",
  "alias",
  "unalias",
  "true",
  "false"
]), ao = {
  id: "bash",
  label: "Bash",
  rules: [
    { re: nt, type: "comment" },
    { re: /\$\{[^}]*\}|\$[A-Za-z_]\w*|\$[0-9@#?$!*_-]/y, type: "function" },
    { re: G, type: "string" },
    { re: fe, type: "string" },
    { re: at, type: "number" },
    xe(/[A-Za-z_][\w-]*/y, Bs)
  ]
}, Us = {
  id: "css",
  label: "CSS",
  rules: [
    { re: Uo, type: "comment" },
    { re: G, type: "string" },
    { re: fe, type: "string" },
    { re: /@[\w-]+/y, type: "keyword" },
    { re: /!important/y, type: "keyword" },
    { re: /#[0-9a-fA-F]{3,8}\b/y, type: "number" },
    { re: /-?\b\d+\.?\d*[a-zA-Z%]*\b/y, type: "number" },
    { re: /[a-zA-Z-]+(?=\s*:)/y, type: "property" },
    xe(/[a-zA-Z-]+/y, /* @__PURE__ */ new Set())
  ]
}, Zo = {
  id: "html",
  label: "HTML",
  rules: [
    { re: /<!--[\s\S]*?-->/y, type: "comment" },
    { re: /<\/?[a-zA-Z][\w:-]*/y, type: "tag" },
    { re: /[a-zA-Z-][\w-]*(?=\s*=)/y, type: "property" },
    { re: G, type: "string" },
    { re: fe, type: "string" },
    { re: /&[\w#]+;/y, type: "keyword" }
  ]
}, Zs = /* @__PURE__ */ new Set([
  "const",
  "let",
  "var",
  "function",
  "return",
  "if",
  "else",
  "for",
  "while",
  "do",
  "switch",
  "case",
  "default",
  "break",
  "continue",
  "class",
  "extends",
  "super",
  "new",
  "this",
  "import",
  "export",
  "from",
  "as",
  "async",
  "await",
  "try",
  "catch",
  "finally",
  "throw",
  "typeof",
  "instanceof",
  "in",
  "of",
  "yield",
  "static",
  "get",
  "set",
  "void",
  "delete",
  "null",
  "undefined",
  "true",
  "false",
  "public",
  "private",
  "protected",
  "readonly",
  "interface",
  "type",
  "enum",
  "implements",
  "namespace",
  "declare",
  "abstract",
  "keyof",
  "satisfies"
]), Fo = {
  id: "javascript",
  label: "JavaScript",
  aliases: ["js"],
  rules: [
    { re: qs, type: "comment" },
    { re: Uo, type: "comment" },
    { re: G, type: "string" },
    { re: fe, type: "string" },
    { re: /`(?:\\.|[^`\\])*`/y, type: "string" },
    { re: /-?\b0[xXbBoO][0-9a-fA-F]+\b|-?\b\d+\.?\d*(?:[eE][+-]?\d+)?\b/y, type: "number" },
    xe(/[A-Za-z_$][\w$]*/y, Zs)
  ]
}, Fs = {
  id: "json",
  label: "JSON",
  rules: [
    Nt(G),
    { re: at, type: "number" },
    xe(/[A-Za-z_]\w*/y, /* @__PURE__ */ new Set(["true", "false", "null"]))
  ]
}, Ks = { id: "plaintext", label: "Plain Text", aliases: ["text"], rules: [] }, Ws = /* @__PURE__ */ new Set([
  "begin",
  "break",
  "catch",
  "class",
  "continue",
  "data",
  "default",
  "do",
  "dynamicparam",
  "else",
  "elseif",
  "end",
  "enum",
  "exit",
  "filter",
  "finally",
  "for",
  "foreach",
  "function",
  "hidden",
  "if",
  "in",
  "param",
  "process",
  "return",
  "static",
  "switch",
  "throw",
  "trap",
  "try",
  "until",
  "using",
  "while",
  "workflow"
]), Xs = [
  "eq",
  "ne",
  "gt",
  "ge",
  "lt",
  "le",
  "like",
  "notlike",
  "match",
  "notmatch",
  "contains",
  "notcontains",
  "in",
  "notin",
  "replace",
  "split"
], Gs = /* @__PURE__ */ new Set([
  ...Xs.flatMap((t) => [t, `c${t}`, `i${t}`]),
  "and",
  "or",
  "not",
  "xor",
  "band",
  "bor",
  "bxor",
  "bnot",
  "shl",
  "shr",
  "is",
  "isnot",
  "as",
  "join",
  "f"
]), Ys = /* @__PURE__ */ new Set([
  "add",
  "clear",
  "close",
  "copy",
  "enter",
  "exit",
  "find",
  "format",
  "get",
  "hide",
  "join",
  "lock",
  "move",
  "new",
  "open",
  "optimize",
  "pop",
  "push",
  "redo",
  "remove",
  "rename",
  "reset",
  "resize",
  "search",
  "select",
  "set",
  "show",
  "skip",
  "split",
  "step",
  "switch",
  "undo",
  "unlock",
  "watch",
  "connect",
  "disconnect",
  "read",
  "receive",
  "send",
  "write",
  "backup",
  "checkpoint",
  "compare",
  "compress",
  "convert",
  "convertfrom",
  "convertto",
  "dismount",
  "edit",
  "expand",
  "export",
  "group",
  "import",
  "initialize",
  "limit",
  "merge",
  "mount",
  "out",
  "publish",
  "restore",
  "save",
  "sync",
  "unpublish",
  "update",
  "approve",
  "assert",
  "build",
  "complete",
  "confirm",
  "deny",
  "deploy",
  "disable",
  "enable",
  "install",
  "invoke",
  "register",
  "request",
  "restart",
  "resume",
  "start",
  "stop",
  "submit",
  "suspend",
  "uninstall",
  "unregister",
  "wait",
  "debug",
  "measure",
  "ping",
  "repair",
  "resolve",
  "test",
  "trace",
  "block",
  "grant",
  "protect",
  "revoke",
  "unblock",
  "unprotect",
  "use",
  "foreach",
  "where",
  "sort",
  "tee"
]);
function Lo(t, e, r) {
  return e[r - t.length - 1] ?? "";
}
const Js = {
  id: "powershell",
  label: "PowerShell",
  aliases: ["pwsh", "ps1"],
  rules: [
    { re: /<#[\s\S]*?#>/y, type: "comment" },
    { re: nt, type: "comment" },
    // Here-strings: the closing quote must start its own line.
    { re: /@"[\s\S]*?\n"@/y, type: "string" },
    { re: /@'[\s\S]*?\n'@/y, type: "string" },
    // Backtick is the escape character; a doubled quote is a literal quote.
    { re: /"(?:`[\s\S]|""|[^"`])*"/y, type: "string" },
    { re: /'(?:''|[^'])*'/y, type: "string" },
    { re: /\$(?:true|false|null)\b/iy, type: "keyword" },
    // $var, $env:Path, $script:count, ${odd name}, and the automatic $_ $$ $? $^.
    { re: /\$\{[^}]*\}|\$(?:[A-Za-z_]\w*:)?[A-Za-z_]\w*|\$[$?^]/y, type: "function" },
    // Splatting: @params.
    { re: /@[A-Za-z_]\w*/y, type: "function" },
    // Type literals: [string], [Net.ServicePointManager], [List[string]].
    { re: /\[[A-Za-z_][\w.]*(?:\[[\w.,\s]*\])?\]/y, type: "property" },
    {
      re: /[A-Za-z]+-[A-Za-z]\w*/y,
      type: (t) => Ys.has(t.slice(0, t.indexOf("-")).toLowerCase()) ? "function" : "plain"
    },
    {
      re: /-[A-Za-z]\w*/y,
      // A hyphen inside a word is not a parameter: openvox-agent-x64.msi, 8.11.0-rc1.
      type: (t, e, r) => /[\w.]/.test(Lo(t, e, r)) ? "plain" : Gs.has(t.slice(1).toLowerCase()) ? "keyword" : "property"
    },
    { re: /\b0x[0-9a-f]+\b|\b\d+(?:\.\d+)?(?:e[+-]?\d+)?(?:[kmgtp]b)?\b/iy, type: "number" },
    {
      re: /[A-Za-z_]\w*/y,
      type: (t, e, r) => {
        const s = Lo(t, e, r);
        return !(s === "." || s === ":" && e[r - t.length - 2] === ":") && Ws.has(t.toLowerCase()) ? "keyword" : e[io(e, r)] === "(" ? "function" : "plain";
      }
    }
  ]
}, Qs = /* @__PURE__ */ new Set([
  "class",
  "define",
  "node",
  "inherits",
  "if",
  "elsif",
  "else",
  "unless",
  "case",
  "and",
  "or",
  "in",
  "undef",
  "true",
  "false",
  "default",
  "import",
  "include",
  "require",
  "contain",
  "function",
  "type",
  "application",
  "produces",
  "consumes",
  "private",
  "return",
  "break",
  "next",
  "each",
  "map",
  "filter",
  "reduce",
  "with",
  "String",
  "Integer",
  "Boolean",
  "Array",
  "Hash",
  "Optional",
  "Enum",
  "Variant",
  "Numeric",
  "Float",
  "Undef",
  "Any",
  "Pattern",
  "Regexp",
  "Sensitive",
  "Struct",
  "Tuple",
  "Type",
  "Callable",
  "Data",
  "Scalar"
]), ei = {
  id: "puppet",
  label: "Puppet",
  aliases: ["pp"],
  rules: [
    { re: nt, type: "comment" },
    { re: G, type: "string" },
    { re: fe, type: "string" },
    { re: /\$[\w:]+/y, type: "function" },
    { re: /[a-zA-Z_][\w:]*(?=\s*\{)/y, type: "tag" },
    { re: /[a-z_]\w*(?=\s*=>)/y, type: "property" },
    { re: at, type: "number" },
    xe(/[A-Za-z_][\w:]*/y, Qs)
  ]
}, ti = /* @__PURE__ */ new Set([
  "def",
  "end",
  "if",
  "elsif",
  "else",
  "unless",
  "while",
  "until",
  "for",
  "in",
  "do",
  "class",
  "module",
  "begin",
  "rescue",
  "ensure",
  "raise",
  "return",
  "yield",
  "break",
  "next",
  "redo",
  "retry",
  "case",
  "when",
  "then",
  "and",
  "or",
  "not",
  "nil",
  "true",
  "false",
  "self",
  "super",
  "require",
  "require_relative",
  "include",
  "extend",
  "attr_accessor",
  "attr_reader",
  "attr_writer",
  "private",
  "protected",
  "public",
  "lambda",
  "proc",
  "new"
]), oi = {
  id: "ruby",
  label: "Ruby",
  aliases: ["rb"],
  rules: [
    { re: nt, type: "comment" },
    { re: /:[A-Za-z_]\w*[?!]?/y, type: "string" },
    { re: /@{1,2}[A-Za-z_]\w*|\$[A-Za-z_]\w*/y, type: "function" },
    { re: G, type: "string" },
    { re: fe, type: "string" },
    { re: at, type: "number" },
    { re: /[A-Z]\w*/y, type: "property" },
    xe(/[a-z_]\w*[?!]?/y, ti)
  ]
}, ri = {
  id: "shell",
  label: "Shell",
  aliases: ["sh"],
  rules: ao.rules
}, si = {
  id: "typescript",
  label: "TypeScript",
  aliases: ["ts"],
  rules: Fo.rules
}, ii = {
  id: "xml",
  label: "XML",
  rules: Zo.rules
}, ai = /* @__PURE__ */ new Set([
  "true",
  "false",
  "yes",
  "no",
  "null",
  "on",
  "off",
  "True",
  "False",
  "Yes",
  "No",
  "Null",
  "On",
  "Off",
  "TRUE",
  "FALSE",
  "YES",
  "NO",
  "NULL",
  "ON",
  "OFF"
]), ni = {
  id: "yaml",
  label: "YAML",
  aliases: ["yml"],
  rules: [
    { re: nt, type: "comment" },
    Nt(G),
    Nt(fe),
    { re: /[A-Za-z_][\w .-]*?(?=:(\s|$))/y, type: "property" },
    { re: /[&*!][A-Za-z_][\w:.]*/y, type: "function" },
    { re: at, type: "number" },
    xe(/[A-Za-z_][\w-]*/y, ai)
  ]
}, li = {
  id: "zsh",
  label: "Zsh",
  rules: ao.rules
}, ci = [
  Ks,
  ao,
  ri,
  li,
  Js,
  ni,
  Fs,
  Fo,
  si,
  Us,
  Zo,
  ii,
  oi,
  ei
], no = /* @__PURE__ */ new Map(), Bt = /* @__PURE__ */ new Set();
function Ko(t) {
  for (const e of [t.id, ...t.aliases ?? []])
    no.set(e, t);
}
ci.forEach(Ko);
function Yi(t) {
  for (const e of t.rules)
    if (!e.re.sticky)
      throw new Error(`vox-code-block: rule ${e.re} in language "${t.id}" needs the sticky (y) flag`);
  Ko(t), Bt.forEach((e) => e());
}
function di(t) {
  return Bt.add(t), () => Bt.delete(t);
}
function hi(t) {
  var e;
  return ((e = no.get(t)) == null ? void 0 : e.label) ?? t;
}
function pi(t, e) {
  var s;
  const r = (s = no.get(e)) == null ? void 0 : s.rules;
  return r != null && r.length ? Ns(t, r) : [{ type: "plain", text: t }];
}
var vi = Object.defineProperty, ui = Object.getOwnPropertyDescriptor, M = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? ui(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && vi(e, r, o), o;
};
function xi(t) {
  const e = t.split(`
`);
  for (; e.length && e[0].trim() === ""; ) e.shift();
  for (; e.length && e[e.length - 1].trim() === ""; ) e.pop();
  const r = e.filter((o) => o.trim() !== "").map((o) => {
    var i;
    return ((i = o.match(/^[ \t]*/)) == null ? void 0 : i[0].length) ?? 0;
  }), s = r.length ? Math.min(...r) : 0;
  return e.map((o) => o.slice(s)).join(`
`);
}
function fi(t) {
  const e = [[]];
  for (const r of t)
    r.text.split(`
`).forEach((s, o) => {
      o > 0 && e.push([]), s && e[e.length - 1].push({ type: r.type, text: s });
    });
  return e;
}
let C = class extends u {
  constructor() {
    super(...arguments), this.language = "", this.filename = "", this.lineNumbers = !1, this.noCopy = !1, this.noHeader = !1, this.noBorder = !1, this.copyLabel = "Copy code", this.copiedLabel = "Copied", this.copiedMessage = "Copied to clipboard", this._code = "", this._copied = !1;
  }
  connectedCallback() {
    super.connectedCallback(), this._unsubscribeLanguages = di(() => this.requestUpdate());
  }
  disconnectedCallback() {
    var t;
    super.disconnectedCallback(), clearTimeout(this._copyResetTimer), (t = this._unsubscribeLanguages) == null || t.call(this);
  }
  _handleSlotChange(t) {
    const r = t.target.assignedNodes({ flatten: !0 }).map((s) => s.textContent ?? "").join("");
    this._code = xi(r);
  }
  async _copy() {
    var t;
    try {
      await navigator.clipboard.writeText(this._code);
    } catch {
      const e = document.createElement("textarea");
      e.value = this._code, e.style.position = "fixed", e.style.opacity = "0", (t = this.shadowRoot) == null || t.appendChild(e), e.select(), document.execCommand("copy"), e.remove();
    }
    this._copied = !0, clearTimeout(this._copyResetTimer), this._copyResetTimer = setTimeout(() => {
      this._copied = !1;
    }, 1500);
  }
  render() {
    const t = hi(this.language), e = fi(pi(this._code, this.language));
    return l`
      <div class="block">
        ${this.noHeader ? v : l`
              <div class="header">
                <span class="meta">
                  ${this.filename ? l`<span class="filename">${this.filename}</span>` : v}
                  ${t ? l`<span class="lang">${t}</span>` : v}
                </span>
                ${this.noCopy ? v : l`
                      <button
                        class="copy"
                        type="button"
                        @click=${this._copy}
                        aria-label=${this._copied ? this.copiedLabel : this.copyLabel}
                      >
                        <svg viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                          ${q[this._copied ? "check" : "copy"]}
                        </svg>
                      </button>
                    `}
              </div>
            `}
        <pre tabindex="0"><code>${e.map(
      (r) => l`<span class="line">${r.map(
        (s) => s.type === "plain" ? s.text : l`<span class="tok-${s.type}">${s.text}</span>`
      )}</span>`
    )}</code></pre>
        <span class="visually-hidden" aria-live="polite">${this._copied ? this.copiedMessage : ""}</span>
      </div>
      <slot @slotchange=${this._handleSlotChange}></slot>
    `;
  }
};
C.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .block {
      border: 1px solid var(--vox-color-border);
      border-radius: var(--vox-radius-md);
      background-color: var(--vox-color-bg-alt);
      overflow: hidden;
    }

    :host([no-border]) .block {
      border: none;
    }

    .header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: var(--vox-space-3);
      padding-block: var(--vox-space-2);
      padding-inline: var(--vox-space-4) var(--vox-space-2);
      border-bottom: 1px solid var(--vox-color-divider);
      font-size: 12px;
    }

    .meta {
      display: flex;
      align-items: baseline;
      gap: var(--vox-space-3);
      min-width: 0;
      overflow: hidden;
      color: var(--vox-color-text-2);
    }

    .filename {
      color: var(--vox-color-text-1);
      font-family: var(--vox-font-family-mono);
      font-weight: 600;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .lang {
      flex: none;
      text-transform: uppercase;
      letter-spacing: 0.04em;
    }

    .copy {
      flex: none;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 28px;
      height: 28px;
      padding: 0;
      border: none;
      border-radius: var(--vox-radius-sm);
      background: none;
      color: var(--vox-color-text-2);
      cursor: pointer;
    }

    .copy:hover {
      background-color: var(--vox-color-brand-soft);
      color: var(--vox-color-brand-1);
    }

    .copy:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .copy svg {
      width: 15px;
      height: 15px;
    }

    pre {
      margin: 0;
      padding: var(--vox-space-4);
      overflow-x: auto;
      white-space: pre;
      tab-size: 2;
      /* Source code reads left-to-right whatever the surrounding page
         does, so the listing keeps its own direction on an RTL page.
         Without this, leading indentation, operators and bracket pairs
         are reordered by the bidi algorithm and the code becomes
         unreadable. The gutter below is written in logical properties,
         which resolve against this LTR context. */
      direction: ltr;
      text-align: start;
    }

    pre:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: -2px;
    }

    code {
      font-family: var(--vox-font-family-mono);
      font-size: 13px;
      line-height: 1.7;
      color: var(--vox-color-text-1);
    }

    .line {
      display: block;
    }

    :host([line-numbers]) code {
      counter-reset: line;
    }

    :host([line-numbers]) .line {
      padding-inline-start: 3.5ch;
      position: relative;
    }

    :host([line-numbers]) .line::before {
      counter-increment: line;
      content: counter(line);
      position: absolute;
      inset-inline-start: 0;
      width: 2.5ch;
      text-align: end;
      color: var(--vox-color-text-2);
      user-select: none;
    }

    .tok-comment {
      color: var(--vox-code-comment);
      font-style: italic;
    }
    .tok-keyword {
      color: var(--vox-code-keyword);
    }
    .tok-string {
      color: var(--vox-code-string);
    }
    .tok-number {
      color: var(--vox-code-number);
    }
    .tok-function {
      color: var(--vox-code-function);
    }
    .tok-property {
      color: var(--vox-code-property);
    }
    .tok-tag {
      color: var(--vox-code-tag);
    }

    slot {
      display: none;
    }

    .visually-hidden {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip: rect(0 0 0 0);
      white-space: nowrap;
    }
  `;
M([
  n()
], C.prototype, "language", 2);
M([
  n()
], C.prototype, "filename", 2);
M([
  n({ type: Boolean, attribute: "line-numbers", reflect: !0 })
], C.prototype, "lineNumbers", 2);
M([
  n({ type: Boolean, attribute: "no-copy" })
], C.prototype, "noCopy", 2);
M([
  n({ type: Boolean, attribute: "no-header" })
], C.prototype, "noHeader", 2);
M([
  n({ type: Boolean, attribute: "no-border", reflect: !0 })
], C.prototype, "noBorder", 2);
M([
  n({ attribute: "copy-label" })
], C.prototype, "copyLabel", 2);
M([
  n({ attribute: "copied-label" })
], C.prototype, "copiedLabel", 2);
M([
  n({ attribute: "copied-message" })
], C.prototype, "copiedMessage", 2);
M([
  O()
], C.prototype, "_code", 2);
M([
  O()
], C.prototype, "_copied", 2);
C = M([
  h("vox-code-block")
], C);
var gi = Object.defineProperty, bi = Object.getOwnPropertyDescriptor, Wo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? bi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && gi(e, r, o), o;
};
let bt = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.hasBody = !1, this.hasActions = !1;
  }
  handleBodySlotChange(t) {
    const e = t.target;
    this.hasBody = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  handleActionsSlotChange(t) {
    const e = t.target;
    this.hasActions = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <div class="band">
        ${this.heading ? l`<h2 class="heading">${this.heading}</h2>` : v}
        <div class="body ${this.hasBody ? "has-content" : ""}">
          <slot @slotchange=${this.handleBodySlotChange}></slot>
        </div>
        <div class="actions ${this.hasActions ? "has-content" : ""}">
          <slot name="actions" @slotchange=${this.handleActionsSlotChange}></slot>
        </div>
      </div>
    `;
  }
};
bt.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .band {
      text-align: center;
      padding: var(--vox-space-8);
      background-color: var(--vox-color-accent-soft);
      border-radius: var(--vox-radius-lg);
    }

    .heading {
      margin: 0;
      font-family: var(--vox-font-family-display);
      font-size: 28px;
      font-weight: 600;
      line-height: 1.3;
      color: var(--vox-color-text-1);
    }

    .body {
      max-width: 36rem;
      margin: var(--vox-space-3) auto 0;
      font-size: 16px;
      line-height: 1.6;
      color: var(--vox-color-text-2);
    }

    .body:not(.has-content) {
      display: none;
    }

    .body ::slotted(a) {
      color: var(--vox-color-brand-1);
      text-decoration: underline;
    }

    .body ::slotted(a:hover) {
      color: var(--vox-color-brand-2);
    }

    .actions {
      display: flex;
      gap: var(--vox-space-3);
      justify-content: center;
      flex-wrap: wrap;
      margin-top: var(--vox-space-6);
    }

    .actions:not(.has-content) {
      display: none;
    }
  `;
Wo([
  n()
], bt.prototype, "heading", 2);
bt = Wo([
  h("vox-cta-band")
], bt);
var mi = Object.defineProperty, yi = Object.getOwnPropertyDescriptor, Xo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? yi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && mi(e, r, o), o;
};
let mt = class extends u {
  constructor() {
    super(...arguments), this.name = "", this.hasIcon = !1;
  }
  handleIconSlotChange(t) {
    const e = t.target;
    this.hasIcon = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <span class="icon ${this.hasIcon ? "has-icon" : ""}">
        <slot name="icon" @slotchange=${this.handleIconSlotChange}></slot>
      </span>
      ${this.name ? l`<span class="sr-only">${this.name}: </span>` : v}
      <slot></slot>
    `;
  }
};
mt.styles = d`
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--vox-space-1);
      font-family: var(--vox-font-family-base);
      font-size: 13px;
      color: var(--vox-color-text-2);
    }

    .icon {
      display: flex;
      flex: none;
      color: var(--vox-color-text-3);
    }

    .icon:not(.has-icon) {
      display: none;
    }

    .sr-only {
      position: absolute;
      width: 1px;
      height: 1px;
      padding: 0;
      margin: -1px;
      overflow: hidden;
      clip: rect(0, 0, 0, 0);
      white-space: nowrap;
      border: 0;
    }
  `;
Xo([
  n()
], mt.prototype, "name", 2);
mt = Xo([
  h("vox-datum")
], mt);
var wi = Object.defineProperty, $i = Object.getOwnPropertyDescriptor, Go = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? $i(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && wi(e, r, o), o;
};
let yt = class extends u {
  constructor() {
    super(...arguments), this.heading = "";
  }
  render() {
    return l`
      <div class="empty">
        <div class="icon" aria-hidden="true"><slot name="icon"></slot></div>
        <h3 class="heading">${this.heading}</h3>
        <div class="body"><slot></slot></div>
        <div class="actions"><slot name="actions"></slot></div>
      </div>
    `;
  }
};
yt.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .empty {
      display: flex;
      flex-direction: column;
      align-items: center;
      text-align: center;
      padding: var(--vox-space-8);
      border: 1px dashed var(--vox-color-border);
      border-radius: var(--vox-radius-lg);
    }

    .icon {
      font-size: 32px;
      margin-bottom: var(--vox-space-3);
    }

    .heading {
      margin: 0;
      font-size: 18px;
      font-weight: 600;
      color: var(--vox-color-text-1);
    }

    .body {
      max-width: 32rem;
      margin-top: var(--vox-space-2);
      font-size: 14px;
      line-height: 1.6;
      color: var(--vox-color-text-2);
    }

    .actions {
      display: flex;
      gap: var(--vox-space-3);
      flex-wrap: wrap;
      justify-content: center;
      margin-top: var(--vox-space-4);
    }
  `;
Go([
  n()
], yt.prototype, "heading", 2);
yt = Go([
  h("vox-empty-state")
], yt);
var _i = Object.defineProperty, Ci = Object.getOwnPropertyDescriptor, lo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ci(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && _i(e, r, o), o;
};
let Ut = class extends u {
  render() {
    return l`
      <footer>
        <div class="inner">
          <div class="columns"><slot></slot></div>
          <div class="bottom"><slot name="bottom"></slot></div>
        </div>
      </footer>
    `;
  }
};
Ut.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
      background-color: var(--vox-color-bg-alt);
      border-top: 1px solid var(--vox-color-divider);
    }

    .inner {
      max-width: 1280px;
      margin: 0 auto;
      padding: var(--vox-space-8) var(--vox-space-6);
    }

    .columns {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
      gap: var(--vox-space-6);
    }

    .bottom {
      margin-top: var(--vox-space-8);
      padding-top: var(--vox-space-4);
      border-top: 1px solid var(--vox-color-divider);
      font-size: 13px;
      color: var(--vox-color-text-2);
    }
  `;
Ut = lo([
  h("vox-footer")
], Ut);
let wt = class extends u {
  constructor() {
    super(...arguments), this.heading = "";
  }
  render() {
    return l`
      <h3 class="heading">${this.heading}</h3>
      <div class="links"><slot></slot></div>
    `;
  }
};
wt.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .heading {
      margin: 0 0 var(--vox-space-3);
      font-size: 13px;
      font-weight: 600;
      letter-spacing: 0.05em;
      text-transform: uppercase;
      color: var(--vox-color-text-1);
    }

    .links {
      display: flex;
      flex-direction: column;
      gap: var(--vox-space-2);
    }

    ::slotted(a) {
      color: var(--vox-color-text-2);
      font-size: 14px;
      text-decoration: none;
    }

    ::slotted(a:hover) {
      color: var(--vox-color-brand-1);
      text-decoration: underline;
    }
  `;
lo([
  n()
], wt.prototype, "heading", 2);
wt = lo([
  h("vox-footer-column")
], wt);
var ki = Object.defineProperty, Oi = Object.getOwnPropertyDescriptor, jt = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Oi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && ki(e, r, o), o;
};
const Mi = "240px";
let Le = class extends u {
  constructor() {
    super(...arguments), this.cols = 0, this.gap = "md";
  }
  updated() {
    const t = this.cols > 0 ? Math.floor(this.cols) : 0;
    if (t && this.min) {
      const e = `(100% - ${t - 1} * var(--_vox-grid-gap, 0px)) / ${t}`;
      this.style.gridTemplateColumns = `repeat(auto-fill, minmax(min(100%, max(${this.min}, ${e})), 1fr))`;
    } else t ? this.style.gridTemplateColumns = `repeat(${t}, minmax(0, 1fr))` : this.style.gridTemplateColumns = `repeat(auto-fit, minmax(min(${this.min || Mi}, 100%), 1fr))`;
  }
  render() {
    return l`<slot></slot>`;
  }
};
Le.styles = d`
    :host {
      display: grid;
      gap: var(--_vox-grid-gap);
    }

    :host([gap='sm']) {
      --_vox-grid-gap: var(--vox-space-2);
    }

    :host([gap='md']) {
      --_vox-grid-gap: var(--vox-space-4);
    }

    :host([gap='lg']) {
      --_vox-grid-gap: var(--vox-space-6);
    }
  `;
jt([
  n({ type: Number })
], Le.prototype, "cols", 2);
jt([
  n()
], Le.prototype, "min", 2);
jt([
  n({ reflect: !0 })
], Le.prototype, "gap", 2);
Le = jt([
  h("vox-grid")
], Le);
var Li = Object.defineProperty, Ai = Object.getOwnPropertyDescriptor, co = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ai(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Li(e, r, o), o;
};
let Ge = class extends u {
  constructor() {
    super(...arguments), this.eyebrow = "", this.heading = "", this.hasActions = !1;
  }
  handleActionsSlotChange(t) {
    const e = t.target;
    this.hasActions = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <header class="hero">
        ${this.eyebrow ? l`<p class="eyebrow">${this.eyebrow}</p>` : v}
        <h1 class="heading">${this.heading}</h1>
        <div class="body"><slot></slot></div>
        <div class="actions ${this.hasActions ? "has-content" : ""}">
          <slot name="actions" @slotchange=${this.handleActionsSlotChange}></slot>
        </div>
      </header>
    `;
  }
};
Ge.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .hero {
      padding: var(--vox-space-8) 0;
      border-bottom: 1px solid var(--vox-color-divider);
    }

    .eyebrow {
      margin: 0 0 var(--vox-space-2);
      font-size: 13px;
      font-weight: 600;
      letter-spacing: 0.05em;
      text-transform: uppercase;
      color: var(--vox-color-accent-1);
    }

    .heading {
      margin: 0;
      font-family: var(--vox-font-family-display);
      font-size: 36px;
      font-weight: 600;
      line-height: 1.25;
      color: var(--vox-color-text-1);
    }

    .body {
      max-width: 44rem;
      margin-top: var(--vox-space-3);
      font-size: 17px;
      line-height: 1.7;
      color: var(--vox-color-text-2);
    }

    .body ::slotted(a) {
      color: var(--vox-color-brand-1);
      text-decoration: underline;
    }

    .body ::slotted(a:hover) {
      color: var(--vox-color-brand-2);
    }

    .actions {
      display: flex;
      gap: var(--vox-space-3);
      flex-wrap: wrap;
      margin-top: var(--vox-space-6);
    }

    .actions:not(.has-content) {
      display: none;
    }
  `;
co([
  n()
], Ge.prototype, "eyebrow", 2);
co([
  n()
], Ge.prototype, "heading", 2);
Ge = co([
  h("vox-hero")
], Ge);
var Pi = Object.defineProperty, Ei = Object.getOwnPropertyDescriptor, ge = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ei(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Pi(e, r, o), o;
};
let Zt = class extends u {
  render() {
    return l`<slot></slot>`;
  }
};
Zt.styles = d`
    :host {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(min(260px, 100%), 1fr));
      gap: var(--vox-space-4);
    }
  `;
Zt = ge([
  h("vox-link-hub")
], Zt);
let Z = class extends u {
  constructor() {
    super(...arguments), this.href = "#", this.heading = "", this.newTabLabel = "(opens in a new tab)", this.hasIcon = !1;
  }
  handleIconSlotChange(t) {
    const e = t.target;
    this.hasIcon = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    const t = this.target === "_blank", e = this.rel ?? (t ? "noreferrer" : void 0), r = t ? l`<svg class="external" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
          <path d="M15 3h6v6" />
          <path d="M10 14 21 3" />
        </svg>` : l`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M5 12h14" />
          <path d="m13 6 6 6-6 6" />
        </svg>`;
    return l`
      <a href=${this.href} target=${f(this.target)} rel=${f(e)}>
        <span class="heading">
          <span class="icon ${this.hasIcon ? "has-icon" : ""}" aria-hidden="true">
            <slot name="icon" @slotchange=${this.handleIconSlotChange}></slot>
          </span>
          ${this.heading}
          ${t ? l`<span class="visually-hidden"> ${this.newTabLabel}</span>` : ""}
          ${r}
        </span>
        <span class="body"><slot></slot></span>
      </a>
    `;
  }
};
Z.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .icon {
      display: flex;
      flex: none;
    }

    .icon:not(.has-icon) {
      display: none;
    }

    a {
      position: relative;
      display: block;
      height: 100%;
      box-sizing: border-box;
      padding: var(--vox-space-4);
      border-bottom: 2px solid var(--vox-color-divider);
      text-decoration: none;
      transition: border-color var(--vox-transition-base);
    }

    a:hover,
    a:focus-visible {
      border-bottom-color: var(--vox-color-brand-1);
    }

    a:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .heading {
      display: flex;
      align-items: center;
      gap: var(--vox-space-2);
      font-size: 16px;
      font-weight: 600;
      color: var(--vox-color-brand-1);
    }

    .heading svg {
      width: 14px;
      height: 14px;
      transition: transform var(--vox-transition-fast);
    }

    a:hover .heading svg {
      transform: translateX(3px);
    }

    /* The arrow means "onward", not "rightward", so it mirrors with the
       text. Once mirrored, a positive translateX nudges it leftward on
       screen — still "onward" — so the hover offset stays positive. The
       hover rule has to be repeated because the mirroring rule above
       outranks the unprefixed one on specificity. */
    :host(:dir(rtl)) .heading svg {
      transform: scaleX(-1);
    }

    :host(:dir(rtl)) a:hover .heading svg {
      transform: scaleX(-1) translateX(3px);
    }

    /* The external-link icon points "out", not "onward", so it isn't
       mirrored in RTL and nudges diagonally on hover. */
    .heading svg.external,
    :host(:dir(rtl)) .heading svg.external {
      transform: none;
    }
    a:hover .heading svg.external,
    :host(:dir(rtl)) a:hover .heading svg.external {
      transform: translate(2px, -2px);
    }

    @media (prefers-reduced-motion: reduce) {
      .heading svg {
        transition: none;
      }
    }

    .visually-hidden {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip: rect(0 0 0 0);
      white-space: nowrap;
    }

    .body {
      margin-top: var(--vox-space-1);
      font-size: 14px;
      line-height: 1.6;
      color: var(--vox-color-text-2);
    }
  `;
ge([
  n()
], Z.prototype, "href", 2);
ge([
  n()
], Z.prototype, "heading", 2);
ge([
  n()
], Z.prototype, "target", 2);
ge([
  n()
], Z.prototype, "rel", 2);
ge([
  n({ attribute: "new-tab-label" })
], Z.prototype, "newTabLabel", 2);
Z = ge([
  h("vox-link-hub-item")
], Z);
var Si = Object.defineProperty, zi = Object.getOwnPropertyDescriptor, ho = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? zi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Si(e, r, o), o;
};
let Ye = class extends u {
  constructor() {
    super(...arguments), this.size = "md", this.label = "Loading";
  }
  render() {
    return l`
      <div role="status">
        <div class="spinner"></div>
        <span class="visually-hidden">${this.label}</span>
      </div>
    `;
  }
};
Ye.styles = d`
    :host {
      display: inline-block;
    }

    .spinner {
      box-sizing: border-box;
      border-radius: 50%;
      border-style: solid;
      border-color: var(--vox-color-brand-soft);
      border-top-color: var(--vox-color-brand-3);
      animation: spin 0.8s linear infinite;
    }

    :host([size='sm']) .spinner {
      width: 16px;
      height: 16px;
      border-width: 2px;
    }

    :host([size='md']) .spinner {
      width: 28px;
      height: 28px;
      border-width: 3px;
    }

    :host([size='lg']) .spinner {
      width: 44px;
      height: 44px;
      border-width: 4px;
    }

    @keyframes spin {
      to {
        transform: rotate(360deg);
      }
    }

    @media (prefers-reduced-motion: reduce) {
      .spinner {
        animation-duration: 2.4s;
      }
    }

    .visually-hidden {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip: rect(0 0 0 0);
      white-space: nowrap;
    }
  `;
ho([
  n({ reflect: !0 })
], Ye.prototype, "size", 2);
ho([
  n()
], Ye.prototype, "label", 2);
Ye = ho([
  h("vox-loader")
], Ye);
var ji = Object.defineProperty, Vi = Object.getOwnPropertyDescriptor, Yo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Vi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && ji(e, r, o), o;
};
let $t = class extends u {
  constructor() {
    super(...arguments), this.label = "Pagination";
  }
  render() {
    return l`
      <nav aria-label=${this.label}>
        <slot></slot>
      </nav>
    `;
  }
};
$t.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    nav {
      display: flex;
      gap: var(--vox-space-1);
      flex-wrap: wrap;
    }

    ::slotted(a),
    ::slotted(span) {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      min-width: 34px;
      height: 34px;
      padding: 0 var(--vox-space-2);
      border-radius: var(--vox-radius-md);
      color: var(--vox-color-text-2);
      font-size: 14px;
      font-weight: 500;
      text-decoration: none;
      transition:
        color var(--vox-transition-fast),
        background-color var(--vox-transition-fast);
    }

    ::slotted(a:hover) {
      color: var(--vox-color-brand-1);
      background-color: var(--vox-color-brand-soft);
    }

    ::slotted([aria-current='page']) {
      background-color: var(--vox-color-brand-3);
      color: var(--vox-color-text-inverse);
      font-weight: 600;
    }
  `;
Yo([
  n()
], $t.prototype, "label", 2);
$t = Yo([
  h("vox-pagination")
], $t);
var Di = Object.defineProperty, Ti = Object.getOwnPropertyDescriptor, po = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ti(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Di(e, r, o), o;
};
let Je = class extends u {
  constructor() {
    super(...arguments), this.attribution = "", this.detail = "";
  }
  render() {
    return l`
      <blockquote>
        <div class="text"><slot></slot></div>
        ${this.attribution ? l`
              <footer>
                <span class="attribution">${this.attribution}</span>
                ${this.detail ? l`<span class="detail"> — ${this.detail}</span>` : v}
              </footer>
            ` : v}
      </blockquote>
    `;
  }
};
Je.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    blockquote {
      margin: 0;
      padding-inline-start: var(--vox-space-6);
      border-inline-start: 4px solid var(--vox-color-accent-3);
    }

    .text {
      font-family: var(--vox-font-family-display);
      font-style: italic;
      font-size: 20px;
      line-height: 1.6;
      color: var(--vox-color-text-1);
    }

    .text::before {
      content: '“';
    }

    .text::after {
      content: '”';
    }

    footer {
      margin-top: var(--vox-space-3);
      font-size: 14px;
    }

    .attribution {
      font-weight: 600;
      color: var(--vox-color-text-1);
    }

    .detail {
      color: var(--vox-color-text-2);
    }
  `;
po([
  n()
], Je.prototype, "attribution", 2);
po([
  n()
], Je.prototype, "detail", 2);
Je = po([
  h("vox-quote")
], Je);
var Hi = Object.defineProperty, Ii = Object.getOwnPropertyDescriptor, ze = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ii(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Hi(e, r, o), o;
};
let Ft = class extends u {
  render() {
    return l`<slot></slot>`;
  }
};
Ft.styles = d`
    :host {
      display: grid;
      /* minmax(0, max-content), not bare max-content: a bare max-content
         track has no upper bound and refuses to shrink, so one long cell
         (a fully-qualified hostname, say) makes the whole grid wider than
         its container and the list bursts out of whatever card holds it.
         The minmax floor lets the track give way when the space is not
         there, while still sizing to content when it is. */
      grid-template-columns: repeat(3, minmax(0, max-content)) 1fr;
      column-gap: var(--vox-space-4);
    }
  `;
Ft = ze([
  h("vox-record-list")
], Ft);
let le = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.size = "md", this.linkLabel = "View {heading}", this.hasMeta = !1, this.hasEnd = !1;
  }
  handleMetaSlotChange(t) {
    const e = t.target;
    this.hasMeta = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  handleEndSlotChange(t) {
    const e = t.target;
    this.hasEnd = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    if (this.size === "sm") {
      const t = l`
        <span class="meta ${this.hasMeta ? "has-meta" : ""}">
          <slot @slotchange=${this.handleMetaSlotChange}></slot>
        </span>
      `;
      return l`
        ${this.href ? l`<a class="cell" href=${this.href}>${this.heading}</a>` : l`<span class="cell">${this.heading}</span>`}
        ${this.hasMeta && this.href ? l`<a class="cell" href=${this.href}>${t}</a>` : l`<span class="cell">${t}</span>`}
        <span class="cell">
          <slot name="end" @slotchange=${this.handleEndSlotChange}></slot>
        </span>
      `;
    }
    return l`
      <div class="row">
        <div class="main">
          ${this.href ? l`<a class="heading" href=${this.href}>${this.heading}</a>` : l`<span class="heading">${this.heading}</span>`}
          <div class="meta ${this.hasMeta ? "has-meta" : ""}">
            <slot @slotchange=${this.handleMetaSlotChange}></slot>
          </div>
        </div>
        <span class="end ${this.hasEnd ? "has-end" : ""}">
          <slot name="end" @slotchange=${this.handleEndSlotChange}></slot>
        </span>
        ${this.href ? l`
              <a
                class="arrow"
                href=${this.href}
                aria-label=${this.linkLabel.replace("{heading}", this.heading)}
              >
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M5 12h14" />
                  <path d="m13 6 6 6-6 6" />
                </svg>
              </a>
            ` : v}
      </div>
    `;
  }
};
le.styles = d`
    :host {
      display: block;
      grid-column: 1 / -1;
      font-family: var(--vox-font-family-base);
    }

    .row {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: var(--vox-space-4);
      padding: var(--vox-space-4) 0;
      border-bottom: 1px solid var(--vox-color-divider);
    }

    :host(:last-child) .row {
      border-bottom: none;
    }

    .main {
      display: flex;
      flex-direction: column;
      gap: var(--vox-space-1);
      min-width: 0;
    }

    .heading {
      font-size: 16px;
      font-weight: 600;
      line-height: 1.4;
    }

    a.heading {
      color: var(--vox-color-brand-1);
      text-decoration: none;
    }

    a.heading:hover,
    a.heading:focus-visible {
      text-decoration: underline;
    }

    a.heading:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    span.heading {
      color: var(--vox-color-text-1);
    }

    .meta {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--vox-space-4);
    }

    .meta:not(.has-meta) {
      display: none;
    }

    .arrow {
      display: flex;
      flex: none;
      align-items: center;
      justify-content: center;
      width: 36px;
      height: 36px;
      border-radius: var(--vox-radius-full);
      background-color: var(--vox-color-bg-soft);
      color: var(--vox-color-brand-1);
      text-decoration: none;
      transition: background-color var(--vox-transition-fast);
    }

    .arrow:hover {
      background-color: var(--vox-color-brand-soft);
    }

    .arrow:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .arrow svg {
      width: 16px;
      height: 16px;
    }

    .end:not(.has-end) {
      display: none;
    }

    /* Small size: heading, meta, and end each become their own subgrid
       column, aligned against the same column in every other size="sm"
       row in the parent <vox-record-list> — the arrow drops out since
       there's no room for it at this density, and the whole "row" is
       really 3 separate grid cells rather than one box, so heading and
       the meta cell each link to href individually. */
    :host([size='sm']) {
      display: grid;
      grid-template-columns: subgrid;
      grid-column: 1 / -1;
      align-items: baseline;
      column-gap: var(--vox-space-4);
      padding: var(--vox-space-2) 0;
      border-bottom: 1px solid var(--vox-color-divider);
      font-size: 13px;
    }

    :host([size='sm']:last-child) {
      border-bottom: none;
    }

    :host([size='sm']) .meta {
      flex-wrap: nowrap;
      gap: var(--vox-space-2);
    }

    .cell {
      color: var(--vox-color-text-2);
      text-decoration: none;
      /* A grid item's automatic minimum size is its min-content width,
         so without this a cell refuses to shrink below its own text and
         the minmax(0, ...) track floors above cannot take effect - the
         row bursts its container regardless. This only lets the cell
         give way; it does not truncate anything, so text still wraps
         unless the consumer asks for something else. */
      min-width: 0;
    }

    a.cell:hover,
    a.cell:focus-visible {
      text-decoration: underline;
    }

    a.cell:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }
  `;
ze([
  n()
], le.prototype, "heading", 2);
ze([
  n()
], le.prototype, "href", 2);
ze([
  n({ reflect: !0 })
], le.prototype, "size", 2);
ze([
  n({ attribute: "link-label" })
], le.prototype, "linkLabel", 2);
le = ze([
  h("vox-record-list-item")
], le);
var Ri = Object.defineProperty, qi = Object.getOwnPropertyDescriptor, be = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? qi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Ri(e, r, o), o;
};
let _t = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.hasDescription = !1;
  }
  handleDescriptionSlotChange(t) {
    const e = t.target;
    this.hasDescription = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    return l`
      <h2 class="heading">${this.heading}</h2>
      <div class="description ${this.hasDescription ? "has-content" : ""}">
        <slot
          name="description"
          @slotchange=${this.handleDescriptionSlotChange}
        ></slot>
      </div>
      <div class="grid">
        <slot></slot>
      </div>
    `;
  }
};
_t.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .heading {
      margin: 0;
      font-size: 22px;
      font-weight: 700;
      line-height: 1.3;
      color: var(--vox-color-text-1);
    }

    .description {
      margin: var(--vox-space-2) 0 0;
      font-size: 15px;
      line-height: 1.7;
      color: var(--vox-color-text-2);
    }

    .description:not(.has-content) {
      display: none;
    }

    .grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
      gap: var(--vox-space-4);
      margin-top: var(--vox-space-6);
    }
  `;
be([
  n()
], _t.prototype, "heading", 2);
_t = be([
  h("vox-sponsor-tier")
], _t);
let ce = class extends u {
  constructor() {
    super(...arguments), this.name = "", this.hasBody = !1;
  }
  handleBodySlotChange(t) {
    const e = t.target;
    this.hasBody = e.assignedNodes({ flatten: !0 }).length > 0, this.requestUpdate();
  }
  render() {
    const t = l`
      <div class="logo ${this.logo ? "has-logo" : ""}">
        ${this.logo ? l`<img src=${this.logo} alt=${this.name} />` : v}
      </div>
      <span class="name">${this.name}</span>
      <div class="body ${this.hasBody ? "has-content" : ""}">
        <slot @slotchange=${this.handleBodySlotChange}></slot>
      </div>
    `;
    return this.href !== void 0 ? l`<a
          class="sponsor"
          href=${this.href}
          target=${this.target ?? v}
          >${t}</a
        >` : l`<div class="sponsor">${t}</div>`;
  }
};
ce.styles = d`
    :host {
      display: block;
    }

    .sponsor {
      display: flex;
      flex-direction: column;
      height: 100%;
      box-sizing: border-box;
      gap: var(--vox-space-3);
      padding: var(--vox-space-4);
      background-color: var(--vox-color-bg-soft);
      border: 1px solid var(--vox-color-bg-soft);
      border-radius: var(--vox-radius-lg);
      font-family: var(--vox-font-family-base);
      text-decoration: none;
      transition: border-color var(--vox-transition-base);
    }

    a.sponsor:hover,
    a.sponsor:focus-visible {
      border-color: var(--vox-color-brand-1);
    }

    a.sponsor:focus-visible {
      outline: 2px solid var(--vox-color-brand-1);
      outline-offset: 2px;
    }

    .logo {
      display: flex;
      align-items: center;
      justify-content: center;
      height: 64px;
      background-color: var(--vox-color-bg-elv);
      border-radius: var(--vox-radius-md);
    }

    .logo:not(.has-logo) {
      display: none;
    }

    .logo img {
      max-width: 80%;
      max-height: 40px;
      object-fit: contain;
    }

    .name {
      font-size: 15px;
      font-weight: 600;
      line-height: 1.4;
      color: var(--vox-color-text-1);
    }

    .body {
      font-size: 13px;
      line-height: 1.6;
      color: var(--vox-color-text-2);
    }

    .body:not(.has-content) {
      display: none;
    }
  `;
be([
  n()
], ce.prototype, "name", 2);
be([
  n()
], ce.prototype, "href", 2);
be([
  n()
], ce.prototype, "logo", 2);
be([
  n()
], ce.prototype, "target", 2);
ce = be([
  h("vox-sponsor")
], ce);
var Ni = Object.defineProperty, Bi = Object.getOwnPropertyDescriptor, vo = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Bi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Ni(e, r, o), o;
};
let Qe = class extends u {
  constructor() {
    super(...arguments), this.value = "", this.label = "";
  }
  render() {
    return l`
      <div class="value">${this.value}</div>
      <div class="label">${this.label}</div>
      <div class="description"><slot></slot></div>
    `;
  }
};
Qe.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .value {
      font-size: 40px;
      font-weight: 700;
      line-height: 1.1;
      color: var(--vox-color-accent-1);
    }

    .label {
      margin-top: var(--vox-space-1);
      font-size: 14px;
      font-weight: 600;
      color: var(--vox-color-text-1);
    }

    .description {
      margin-top: var(--vox-space-1);
      font-size: 13px;
      line-height: 1.6;
      color: var(--vox-color-text-2);
    }
  `;
vo([
  n()
], Qe.prototype, "value", 2);
vo([
  n()
], Qe.prototype, "label", 2);
Qe = vo([
  h("vox-stat")
], Qe);
var Ui = Object.defineProperty, Zi = Object.getOwnPropertyDescriptor, Y = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Zi(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Ui(e, r, o), o;
};
let Ct = class extends u {
  constructor() {
    super(...arguments), this.label = "Progress";
  }
  numberSteps() {
    this.querySelectorAll("vox-step").forEach((t, e) => {
      t.number = e + 1;
    });
  }
  render() {
    return l`
      <div class="steps" role="list" aria-label=${this.label}>
        <slot @slotchange=${this.numberSteps}></slot>
      </div>
    `;
  }
};
Ct.styles = d`
    :host {
      display: block;
    }

    .steps {
      display: flex;
      align-items: flex-start;
    }

    ::slotted(vox-step) {
      flex: 1 1 0;
    }
  `;
Y([
  n()
], Ct.prototype, "label", 2);
Ct = Y([
  h("vox-step-indicator")
], Ct);
let F = class extends u {
  constructor() {
    super(...arguments), this.label = "", this.state = "upcoming", this.number = 1, this.completeText = "complete", this.upcomingText = "upcoming";
  }
  render() {
    return l`
      <div
        class="step"
        role="listitem"
        aria-current=${this.state === "current" ? "step" : "false"}
      >
        <span class="marker">
          ${this.state === "complete" ? l`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="m4 12 5 5L20 6" />
              </svg>` : this.number}
        </span>
        <span class="label">
          ${this.label}
          ${this.state !== "current" ? l`<span class="visually-hidden">
                (${this.state === "complete" ? this.completeText : this.upcomingText})
              </span>` : v}
        </span>
      </div>
    `;
  }
};
F.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .step {
      position: relative;
      display: flex;
      flex-direction: column;
      align-items: center;
      text-align: center;
      gap: var(--vox-space-2);
      padding: 0 var(--vox-space-2);
    }

    /* Connector line to the previous step. */
    :host(:not(:first-child)) .step::before {
      content: '';
      position: absolute;
      top: 14px;
      inset-inline-end: 50%;
      width: 100%;
      height: 2px;
      background-color: var(--vox-color-divider);
      z-index: 0;
    }

    :host([state='complete']) .step::before {
      background-color: var(--vox-color-brand-3);
    }

    .marker {
      position: relative;
      z-index: 1;
      display: flex;
      align-items: center;
      justify-content: center;
      width: 28px;
      height: 28px;
      border-radius: 50%;
      border: 2px solid var(--vox-color-divider);
      background-color: var(--vox-color-bg);
      color: var(--vox-color-text-2);
      font-size: 13px;
      font-weight: 600;
    }

    :host([state='complete']) .marker {
      background-color: var(--vox-color-brand-3);
      border-color: var(--vox-color-brand-3);
      color: var(--vox-color-text-inverse);
    }

    :host([state='current']) .marker {
      border-color: var(--vox-color-brand-3);
      color: var(--vox-color-brand-1);
    }

    .marker svg {
      width: 14px;
      height: 14px;
    }

    .label {
      font-size: 13px;
      color: var(--vox-color-text-2);
    }

    :host([state='current']) .label {
      font-weight: 600;
      color: var(--vox-color-text-1);
    }

    .visually-hidden {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip: rect(0 0 0 0);
      white-space: nowrap;
    }
  `;
Y([
  n()
], F.prototype, "label", 2);
Y([
  n({ reflect: !0 })
], F.prototype, "state", 2);
Y([
  n({ type: Number })
], F.prototype, "number", 2);
Y([
  n({ attribute: "complete-text" })
], F.prototype, "completeText", 2);
Y([
  n({ attribute: "upcoming-text" })
], F.prototype, "upcomingText", 2);
F = Y([
  h("vox-step")
], F);
var Fi = Object.defineProperty, Ki = Object.getOwnPropertyDescriptor, Vt = (t, e, r, s) => {
  for (var o = s > 1 ? void 0 : s ? Ki(e, r) : e, i = t.length - 1, a; i >= 0; i--)
    (a = t[i]) && (o = (s ? a(e, r, o) : a(o)) || o);
  return s && o && Fi(e, r, o), o;
};
let Kt = class extends u {
  render() {
    return l`<slot></slot>`;
  }
};
Kt.styles = d`
    :host {
      display: block;
    }
  `;
Kt = Vt([
  h("vox-timeline")
], Kt);
let et = class extends u {
  constructor() {
    super(...arguments), this.heading = "", this.date = "";
  }
  render() {
    return l`
      <div class="item">
        <span class="dot" aria-hidden="true"></span>
        ${this.date ? l`<div class="date">${this.date}</div>` : v}
        <h3 class="heading">${this.heading}</h3>
        <div class="body"><slot></slot></div>
      </div>
    `;
  }
};
et.styles = d`
    :host {
      display: block;
      font-family: var(--vox-font-family-base);
    }

    .item {
      position: relative;
      padding-block: 0 var(--vox-space-6);
      padding-inline: var(--vox-space-6) 0;
      border-inline-start: 2px solid var(--vox-color-divider);
    }

    :host(:last-child) .item {
      border-inline-start-color: transparent;
      padding-bottom: 0;
    }

    .dot {
      position: absolute;
      top: 4px;
      inset-inline-start: -7px;
      width: 12px;
      height: 12px;
      border-radius: 50%;
      background-color: var(--vox-color-accent-3);
      border: 2px solid var(--vox-color-bg);
    }

    .date {
      font-size: 12px;
      font-weight: 600;
      letter-spacing: 0.05em;
      text-transform: uppercase;
      color: var(--vox-color-text-3);
    }

    .heading {
      margin: var(--vox-space-1) 0 0;
      font-size: 16px;
      font-weight: 600;
      color: var(--vox-color-text-1);
    }

    .body {
      margin-top: var(--vox-space-1);
      font-size: 14px;
      line-height: 1.6;
      color: var(--vox-color-text-2);
    }
  `;
Vt([
  n()
], et.prototype, "heading", 2);
Vt([
  n()
], et.prototype, "date", 2);
et = Vt([
  h("vox-timeline-item")
], et);
export {
  ft as VoxAccordion,
  ne as VoxAccordionItem,
  U as VoxAlert,
  se as VoxAvatar,
  gt as VoxBadge,
  Ne as VoxBillboard,
  vt as VoxBreadcrumbs,
  V as VoxButton,
  We as VoxCalendarTile,
  Xe as VoxCallout,
  Me as VoxCard,
  _e as VoxCheckbox,
  C as VoxCodeBlock,
  w as VoxCombobox,
  we as VoxCta,
  bt as VoxCtaBand,
  mt as VoxDatum,
  B as VoxDialog,
  ae as VoxDisclosure,
  Ke as VoxDropdown,
  yt as VoxEmptyState,
  P as VoxFileInput,
  Ut as VoxFooter,
  wt as VoxFooterColumn,
  Le as VoxGrid,
  E as VoxHeader,
  Ge as VoxHero,
  re as VoxIcon,
  $ as VoxInput,
  Rt as VoxInputGroup,
  Zt as VoxLinkHub,
  Z as VoxLinkHubItem,
  Ye as VoxLoader,
  Oe as VoxMenu,
  $t as VoxPagination,
  Je as VoxQuote,
  Ce as VoxRadio,
  Re as VoxRadioGroup,
  A as VoxRange,
  Ft as VoxRecordList,
  le as VoxRecordListItem,
  D as VoxSelect,
  S as VoxSeriesNav,
  ke as VoxSidenav,
  ie as VoxSidenavGroup,
  Be as VoxSidenavItem,
  ce as VoxSponsor,
  _t as VoxSponsorTier,
  Qe as VoxStat,
  F as VoxStep,
  Ct as VoxStepIndicator,
  ut as VoxSubnav,
  qe as VoxSwitch,
  Ue as VoxTab,
  Ze as VoxTabPanel,
  qt as VoxTabs,
  N as VoxTextarea,
  $e as VoxThemeToggle,
  Kt as VoxTimeline,
  et as VoxTimelineItem,
  xt as VoxToc,
  Fe as VoxTocItem,
  xe as identifierRule,
  Nt as quotedPropertyRule,
  Yi as registerLanguage
};
