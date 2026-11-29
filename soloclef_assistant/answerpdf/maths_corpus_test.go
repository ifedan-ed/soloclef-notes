package answerpdf

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// mathsCase is one formula of the maths corpus: what KaTeX draws in the
// chat, in realistic use, and the Typst it is translated to (pinned, so a
// change to the translation is a change to this table someone looked at).
type mathsCase struct {
	category string
	latex    string
	typst    string
}

// mathsCorpus is the corpus: every kind of command, environment,
// delimiter, accent, font, spacing and symbol the chat's KaTeX draws, each
// in the way an answer uses it, and whole formulas from medicine,
// chemistry, statistics and physics answers. The contact sheet
// (TestMathsContactSheet) draws each beside KaTeX's drawing of it.
var mathsCorpus = []mathsCase{
	// Arithmetic: fractions, roots, powers, scripts, primes, numbers.
	{"arithmetic", `\frac{a+b}{c-d}`, `frac(a plus b, c minus d)`},
	{"arithmetic", `\dfrac{1}{2} + \tfrac{1}{3} + \cfrac{1}{1+\cfrac{1}{x}}`, `display(frac(1, 2)) plus inline(frac(1, 3)) plus display(frac(1, 1 plus display(frac(1, x))))`},
	{"arithmetic", `{a \over b} + {n \choose k}`, `frac(a, b) plus binom(n, k)`},
	{"arithmetic", `\sqrt{x^2+y^2}, \sqrt[3]{8} = 2, \sqrt[n]{a}`, `sqrt(x^(2) plus y^(2)) comma root(3, 8) eq 2 comma root(n, a)`},
	{"arithmetic", `x^{2n+1}, e^{-x^2/2}, a_{ij}^{(k)}, x_1, x_{n-1}`, `x^(2 n plus 1) comma e^(minus x^(2) slash 2) comma a_(i j)^(paren.l k paren.r) comma x_(1) comma x_(n minus 1)`},
	{"arithmetic", `f'(x), f''(x), f'''(x), g^\prime, y^{\prime\prime}`, `f' paren.l x paren.r comma f'' paren.l x paren.r comma f''' paren.l x paren.r comma g^(prime) comma y^(prime prime)`},
	{"arithmetic", `3.14159, 1{,}000{,}000, 0.5\%, -273.15, 6.022 \times 10^{23}`, `3.14159 comma 1 class("normal", comma) 000 class("normal", comma) 000 comma 0.5 percent comma minus 273.15 comma 6.022 times 10^(23)`},
	{"arithmetic", `(a+b)^2 = a^2 + 2ab + b^2`, `paren.l a plus b paren.r^(2) eq a^(2) plus 2 a b plus b^(2)`},
	{"arithmetic", `x = -b/2a, \quad y = (a+b)/(c+d)`, `x eq minus b slash 2 a comma quad y eq paren.l a plus b paren.r slash paren.l c plus d paren.r`},
	{"arithmetic", `{}^{14}_{6}\mathrm{C}, {}^{235}\mathrm{U}`, `attach(upright(C), tl: 14, bl: 6) comma^(235) upright(U)`},
	{"arithmetic", `\frac12, \frac{\partial^2 u}{\partial t^2}`, `frac(1, 2) comma frac(partial^(2) u, partial t^(2))`},
	// Letters.
	{"letters", `\alpha \beta \gamma \delta \epsilon \varepsilon \zeta \eta \theta \vartheta \iota \kappa \varkappa \lambda \mu \nu \xi \pi \varpi \rho \varrho \sigma \varsigma \tau \upsilon \phi \varphi \chi \psi \omega`, `alpha beta gamma delta epsilon.alt epsilon zeta eta theta theta.alt iota kappa class("normal", ϰ) lambda mu nu xi pi pi.alt rho rho.alt sigma sigma.alt tau upsilon phi.alt phi chi psi omega`},
	{"letters", `\Gamma \Delta \Theta \Lambda \Xi \Pi \Sigma \Upsilon \Phi \Psi \Omega, \varGamma \varDelta \varOmega`, `Gamma Delta Theta Lambda Xi Pi Sigma Upsilon Phi Psi Omega comma italic(Gamma) italic(Delta) italic(Omega)`},
	{"letters", `\Alpha \Beta \Epsilon, \hbar, \ell, \imath, \jmath, \aleph, \beth, \wp, \Re, \Im, \partial, \nabla, \infty`, `upright(A) upright(B) upright(E) comma planck comma ell comma dotless.i comma dotless.j comma aleph comma beth comma "℘" comma Re comma Im comma partial comma nabla comma infinity`},
	{"letters", `α + β = γ, \quad θ ≤ π, \quad Δx → 0`, `alpha plus beta eq gamma comma quad theta lt.eq pi comma quad Delta x arrow.r 0`},
	// Relations and operators.
	{"relations", `a = b, a \ne b, a \neq b, a < b, a > b, a \le b, a \ge b, a \leq b, a \geq b, a \leqslant b, a \geqslant b`, `a eq b comma a eq.not b comma a eq.not b comma a lt b comma a gt b comma a lt.eq b comma a gt.eq b comma a lt.eq b comma a gt.eq b comma a lt.eq.slant b comma a gt.eq.slant b`},
	{"relations", `a \approx b, a \sim b, a \simeq b, a \cong b, a \equiv b \pmod{n}, a \propto b, a \ll b, a \gg b`, `a approx b comma a tilde.op b comma a tilde.eq b comma a tilde.equiv b comma a equiv b quad paren.l upright("mod") thin n paren.r comma a prop b comma a lt.double b comma a gt.double b`},
	{"relations", `x \in A, x \notin B, A \subset B, A \subseteq B, A \supset B, A \supseteq B, A \subsetneq B, \emptyset, \varnothing`, `x in A comma x in.not B comma A subset B comma A subset.eq B comma A supset B comma A supset.eq B comma A subset.neq B comma nothing comma nothing`},
	{"relations", `a \mid b, a \nmid b, \ell_1 \parallel \ell_2, \ell_1 \perp \ell_2, p \vdash q, \models, a \prec b, a \succeq b`, `a divides b comma a divides.not b comma ell_(1) parallel ell_(2) comma ell_(1) perp ell_(2) comma p tack.r q comma class("relation", ⊨) comma a prec b comma a succ.eq b`},
	{"relations", `a \not= b, x \not\in A, a \not< b, A \not\subset B, a \not\equiv b, x \nleq y, x \ngeq y, a \nsim b, A \nsubseteq B`, `a eq.not b comma x in.not A comma a lt.not b comma A subset.not B comma a equiv.not b comma x class("relation", ≰) y comma x class("relation", ≱) y comma a class("relation", ≁) b comma A class("relation", ⊈) B`},
	{"relations", `\lesssim, \gtrsim, \lessgtr, \between, \doteq, \triangleq, \coloneqq, \eqqcolon, \asymp, \bowtie, \vDash, \trianglelefteq`, `lt.tilde comma gt.tilde comma class("relation", ≶) comma class("relation", ≬) comma eq.dot comma eq.delta comma colon.eq comma class("relation", eq colon) comma asymp comma class("relation", ⋈) comma class("relation", ⊨) comma class("relation", ⊴)`},
	{"operators", `a \pm b, a \mp b, a \times b, a \div b, a \cdot b, a \ast b, a \star b, f \circ g, a \bullet b`, `a plus.minus b comma a minus.plus b comma a times b comma a div b comma a dot.op b comma a ast.op b comma a star.op b comma f compose g comma a bullet b`},
	{"operators", `A \cup B, A \cap B, A \setminus B, A \oplus B, A \otimes B, A \odot B, p \wedge q, p \vee q, \neg p, \lnot p`, `A union B comma A inter B comma A without B comma A plus.o B comma A times.o B comma A dot.o B comma p and q comma p or q comma not p comma not p`},
	{"operators", `\forall x \exists y, \nexists z, \therefore, \because, \top, \bot, \angle ABC, \triangle ABC, 90^\circ, 45\degree`, `forall x exists y comma exists.not z comma therefore comma because comma top comma bot comma angle A B C comma class("normal", triangle.stroked.t) A B C comma 90^(compose) comma 45 degree`},
	{"operators", `\%, \$, \&, \#, \_, \{ x \}, \backslash, \dagger, \ddagger, \S, \P, \copyright, \checkmark`, `percent comma dollar comma amp comma hash comma underscore comma brace.l x brace.r comma backslash comma dagger comma dagger.double comma section comma pilcrow comma copyright comma checkmark`},
	{"operators", `a \bmod b, \gcd(a, b), \operatorname{lcm}(a,b), x \equiv 1 \pmod{7}, a \equiv b \mod m, a \equiv b \pod{m}`, `a class("binary", upright("mod")) b comma gcd paren.l a comma b paren.r comma op(upright(l c m)) paren.l a comma b paren.r comma x equiv 1 quad paren.l upright("mod") thin 7 paren.r comma a equiv b quad upright("mod") thin m comma a equiv b quad paren.l m paren.r`},
	// Arrows.
	{"arrows", `\to, \rightarrow, \leftarrow, \leftrightarrow, \Rightarrow, \Leftarrow, \Leftrightarrow, \implies, \impliedby, \iff`, `arrow.r comma arrow.r comma arrow.l comma arrow.l.r comma arrow.r.double comma arrow.l.double comma arrow.l.r.double comma thick arrow.r.double.long thick comma thick arrow.l.double.long thick comma thick arrow.l.r.double.long thick`},
	{"arrows", `\longrightarrow, \longleftarrow, \Longrightarrow, \mapsto, \longmapsto, \uparrow, \downarrow, \updownarrow, \Uparrow, \nearrow, \searrow`, `arrow.r.long comma arrow.l.long comma arrow.r.double.long comma arrow.r.bar comma arrow.r.long.bar comma arrow.t comma arrow.b comma arrow.t.b comma arrow.t.double comma arrow.tr comma arrow.br`},
	{"arrows", `\hookrightarrow, \twoheadrightarrow, \rightleftharpoons, \leftrightharpoons, \rightharpoonup, \leadsto, \circlearrowleft, \curvearrowright`, `arrow.r.hook comma class("relation", ↠) comma harpoons.rtlb comma harpoons.ltrb comma harpoon.rt comma arrow.r.squiggly comma class("relation", ↺) comma class("relation", ↷)`},
	{"arrows", `A \xrightarrow{f} B, A \xleftarrow[g]{f} B, A \xRightarrow{\text{heat}} B, \xrightleftharpoons[k_2]{k_1}, \xmapsto{x}, \xlongequal{\text{def}}`, `A stretch(arrow.r, size: #(100% + 0.8em))^(f) B comma A stretch(arrow.l, size: #(100% + 0.8em))^(f)_(g) B comma A stretch(arrow.r.double, size: #(100% + 0.8em))^(mtext("heat")) B comma stretch(harpoons.rtlb, size: #(100% + 0.8em))^(k_(1))_(k_(2)) comma stretch(arrow.r.bar, size: #(100% + 0.8em))^(x) comma stretch(eq, size: #(100% + 0.8em))^(mtext("def"))`},
	// Delimiters.
	{"delimiters", `\left( \frac{a}{b} \right), \left[ x \right], \left\{ x \right\}, \left| x \right|, \left\| v \right\|`, `lr(paren.l frac(a, b) paren.r) comma lr(bracket.l x bracket.r) comma lr(brace.l x brace.r) comma lr(bar.v x bar.v) comma lr(bar.v.double v bar.v.double)`},
	{"delimiters", `\left\langle u, v \right\rangle, \left\lfloor x \right\rfloor, \left\lceil x \right\rceil, \left. \frac{df}{dx} \right|_{x=0}`, `lr(chevron.l u comma v chevron.r) comma lr(floor.l x floor.r) comma lr(ceil.l x ceil.r) comma lr(frac(d f, d x) bar.v)_(x eq 0)`},
	{"delimiters", `\left\{ x \in \mathbb{R} \;\middle|\; x > 0 \right\}`, `lr(brace.l x in bb(R) thick mid(bar.v) thick x gt 0 brace.r)`},
	{"delimiters", `\big( \Big( \bigg( \Bigg( x \Bigg) \bigg) \Big) \big), \bigl[ a \bigr], \Bigl\{ b \Bigr\}`, `lr(paren.l, size: #1.2em) lr(paren.l, size: #1.8em) lr(paren.l, size: #2.4em) lr(paren.l, size: #3em) x lr(paren.r, size: #3em) lr(paren.r, size: #2.4em) lr(paren.r, size: #1.8em) lr(paren.r, size: #1.2em) comma lr(bracket.l, size: #1.2em) a lr(bracket.r, size: #1.2em) comma lr(brace.l, size: #1.8em) b lr(brace.r, size: #1.8em)`},
	{"delimiters", `|x|, \lvert x \rvert, \lVert v \rVert, \vert y \vert, \Vert w \Vert, \langle x \rangle, \lfloor x \rfloor, \lceil x \rceil`, `class("normal", bar.v) x class("normal", bar.v) comma class("opening", bar.v) x class("closing", bar.v) comma class("opening", bar.v.double) v class("closing", bar.v.double) comma class("normal", bar.v) y class("normal", bar.v) comma class("normal", bar.v.double) w class("normal", bar.v.double) comma chevron.l x chevron.r comma floor.l x floor.r comma ceil.l x ceil.r`},
	{"delimiters", `\{1, 2, 3\}, [0, 1), (a, b], \lbrack x \rbrack, \lbrace y \rbrace`, `brace.l 1 comma 2 comma 3 brace.r comma bracket.l 0 comma 1 paren.r comma paren.l a comma b bracket.r comma bracket.l x bracket.r comma brace.l y brace.r`},
	// Accents.
	{"accents", `\hat{\theta}, \widehat{ABC}, \bar{x}, \overline{AB}, \underline{x}, \vec{v}, \overrightarrow{AB}, \overleftarrow{AB}`, `hat(theta) comma hat(A B C) comma macron(x) comma overline(A B) comma underline(x) comma arrow(v) comma arrow(A B) comma arrow.l(A B)`},
	{"accents", `\dot{x}, \ddot{x}, \dddot{x}, \tilde{a}, \widetilde{xyz}, \check{c}, \breve{u}, \acute{a}, \grave{a}, \mathring{A}`, `dot(x) comma dot.double(x) comma dot.triple(x) comma tilde(a) comma tilde(x y z) comma caron(c) comma breve(u) comma acute(a) comma grave(a) comma circle(A)`},
	{"accents", `\overleftrightarrow{AB}, \underrightarrow{AB}, \utilde{u}, \widecheck{x}, \overline{\overline{z}}, \hat{\mathbf{n}}`, `arrow.l.r(A B) comma limits(A B)_(arrow.r) comma limits(u)_(tilde.op) comma caron(x) comma overline(overline(z)) comma hat(upright(bold(n)))`},
	// Fonts.
	{"fonts", `\mathbb{R}, \mathbb{N}, \mathbb{Z}, \mathbb{Q}, \mathbb{C}, \R, \N, \Z, \Reals`, `bb(R) comma bb(N) comma bb(Z) comma bb(Q) comma bb(C) comma bb(R) comma bb(N) comma bb(Z) comma bb(R)`},
	{"fonts", `\mathcal{L}, \mathcal{O}(n \log n), \mathscr{F}, \mathfrak{g}, \mathfrak{su}(2)`, `cal(L) comma cal(O) paren.l n log n paren.r comma scr(F) comma frak(g) comma frak(s u) paren.l 2 paren.r`},
	{"fonts", `\mathbf{F} = m\mathbf{a}, \boldsymbol{\mu}, \bm{x}, \mathrm{d}x, \mathit{diff}, \mathsf{T}, \mathtt{code}`, `upright(bold(F)) eq m upright(bold(a)) comma bold(mu) comma bold(x) comma upright(d) x comma italic(d i f f) comma upright(sans(T)) comma mono(c o d e)`},
	{"fonts", `{\bf v}, {\rm const}, {\it abc}, {\cal A}, \Bbb{R}, \bold{x}`, `upright(bold(v)) comma upright(c o n s t) comma italic(a b c) comma cal(A) comma bb(R) comma upright(bold(x))`},
	// Text in maths.
	{"text", `\text{if } x \ge 0, \quad \text{otherwise}`, `mtext("if") x gt.eq 0 comma quad mtext("otherwise")`},
	{"text", `\text{BMI} = \frac{\text{weight (kg)}}{\text{height (m)}^2}`, `mtext("BMI") eq frac(mtext("weight (kg)"), mtext("height (m)")^(2))`},
	{"text", `\text{50\% of patients}, \text{caf\'e}, \text{na\"ive}, \text{\$5 \& more}`, `mtext("50% of patients") comma mtext("café") comma mtext("naïve") comma mtext("$5 & more")`},
	{"text", `\text{for all $x > 0$}, \textbf{Step 1}, \textit{n.b.}, \texttt{code}, \textsf{sans}, \textrm{roman}, \mbox{box}`, `mtext("for all") x gt 0 comma mtextbf("Step 1") comma mtextit("n.b.") comma mtexttt("code") comma mtextsf("sans") comma mtext("roman") comma mtext("box")`},
	{"text", `\operatorname{erf}(x), \operatorname{arg\,max}_\theta, \operatorname*{arg\,min}_{x \in X} f(x), \operatorname{SpO_2}`, `op(upright(e r f)) paren.l x paren.r comma op(upright(a r g thin m a x))_(theta) comma op(upright(a r g thin m i n), limits: #true)_(x in X) f paren.l x paren.r comma op(upright(S p O_(2)))`},
	{"text", `\sin x, \cos^2 \theta, \tan, \log_2 n, \ln x, \exp(x), \det A, \dim V, \ker f, \max_{i} a_i, \sup, \inf`, `sin x comma cos^(2) theta comma tan comma log_(2) n comma ln x comma exp paren.l x paren.r comma det A comma dim V comma ker f comma max_(i) a_(i) comma sup comma inf`},
	// Big operators and limits.
	{"big operators", `\sum_{i=1}^{n} i = \frac{n(n+1)}{2}`, `sum_(i eq 1)^(n) i eq frac(n paren.l n plus 1 paren.r, 2)`},
	{"big operators", `\prod_{k=1}^{n} k = n!, \coprod, \bigcup_{i} A_i, \bigcap_{i} B_i, \bigoplus_k V_k, \bigotimes`, `product_(k eq 1)^(n) k eq n excl comma product.co comma union.big_(i) A_(i) comma inter.big_(i) B_(i) comma plus.o.big_(k) V_(k) comma times.o.big`},
	{"big operators", `\int_0^1 x^2\,dx, \iint_D f\,dA, \iiint_V \rho\,dV, \oint_C \mathbf{F} \cdot d\mathbf{r}, \oiint_S`, `integral_(0)^(1) x^(2) thin d x comma integral.double_(D) f thin d A comma integral.triple_(V) rho thin d V comma integral.cont_(C) upright(bold(F)) dot.op d upright(bold(r)) comma integral.surf_(S)`},
	{"big operators", `\lim_{x \to 0} \frac{\sin x}{x} = 1, \lim_{n \to \infty} \left(1 + \frac{1}{n}\right)^n = e`, `lim_(x arrow.r 0) frac(sin x, x) eq 1 comma lim_(n arrow.r infinity) lr(paren.l 1 plus frac(1, n) paren.r)^(n) eq e`},
	{"big operators", `\sum\limits_{i=1}^n, \int\limits_a^b, \sum\nolimits_i, \liminf_{n}, \limsup_{n}, \varliminf, \plim`, `limits(sum)_(i eq 1)^(n) comma limits(integral)_(a)^(b) comma scripts(sum)_(i) comma liminf_(n) comma limsup_(n) comma op(upright(underline(l i m)), limits: #true) comma op(upright(p l i m), limits: #true)`},
	{"big operators", `\sum_{\substack{0 \le i \le m \\ 0 < j < n}} P(i, j)`, `sum_(0 lt.eq i lt.eq m #linebreak() 0 lt j lt n) P paren.l i comma j paren.r`},
	{"big operators", `\int_{-\infty}^{\infty} e^{-x^2}\,dx = \sqrt{\pi}`, `integral_(minus infinity)^(infinity) e^(minus x^(2)) thin d x eq sqrt(pi)`},
	// Environments.
	{"environments", `\begin{matrix} a & b \\ c & d \end{matrix}`, `mat(delim: #none, column-gap: #1em, row-gap: #0.4em, a, b; c, d)`},
	{"environments", `\begin{pmatrix} 1 & 0 \\ 0 & 1 \end{pmatrix} \begin{bmatrix} x \\ y \end{bmatrix} = \begin{Bmatrix} 1 \\ 2 \end{Bmatrix}`, `mat(delim: "(", column-gap: #1em, row-gap: #0.4em, 1, 0; 0, 1) mat(delim: "[", column-gap: #1em, row-gap: #0.4em, x; y) eq mat(delim: "{", column-gap: #1em, row-gap: #0.4em, 1; 2)`},
	{"environments", `\det \begin{vmatrix} a & b \\ c & d \end{vmatrix} = ad - bc, \quad \begin{Vmatrix} A \end{Vmatrix}`, `det mat(delim: "|", column-gap: #1em, row-gap: #0.4em, a, b; c, d) eq a d minus b c comma quad mat(delim: "‖", column-gap: #1em, row-gap: #0.4em, A)`},
	{"environments", `A = \begin{pmatrix} a_{11} & \cdots & a_{1n} \\ \vdots & \ddots & \vdots \\ a_{m1} & \cdots & a_{mn} \end{pmatrix}`, `A eq mat(delim: "(", column-gap: #1em, row-gap: #0.4em, a_(11), dots.h.c, a_(1 n); dots.v, dots.down, dots.v; a_(m 1), dots.h.c, a_(m n))`},
	{"environments", `\left[\begin{array}{cc|c} 1 & 2 & 3 \\ 4 & 5 & 6 \end{array}\right]`, `lr(bracket.l mat(delim: #none, column-gap: #1em, row-gap: #0.4em, align: #center, augment: #(vline: (2,), stroke: 0.5pt), 1, 2, 3; 4, 5, 6) bracket.r)`},
	{"environments", `\begin{array}{|l|r|} \hline x & 1 \\ \hline y & 2 \\ \hline \end{array}`, `mat(delim: #none, column-gap: #1em, row-gap: #0.4em, augment: #(hline: (1,), vline: (1,), stroke: 0.5pt), x, 1; y, 2)`},
	{"environments", `f(x) = \begin{cases} x^2 & \text{if } x \ge 0 \\ -x & \text{if } x < 0 \end{cases}`, `f paren.l x paren.r eq cases(x^(2) & quad mtext("if") x gt.eq 0, minus x & quad mtext("if") x lt 0)`},
	{"environments", `\begin{dcases} \frac{1}{2} & x > 0 \\ 0 & \text{otherwise} \end{dcases}, \begin{rcases} a \\ b \end{rcases} \text{ both}`, `cases(display(frac(1, 2)) & quad display(x gt 0), display(0) & quad display(mtext("otherwise"))) comma cases(reverse: #true, a, b) mtext("both")`},
	{"environments", `\begin{aligned} (a+b)^2 &= (a+b)(a+b) \\ &= a^2 + 2ab + b^2 \end{aligned}`, `maligned(paren.l a plus b paren.r^(2) & eq paren.l a plus b paren.r paren.l a plus b paren.r #linebreak() & eq a^(2) plus 2 a b plus b^(2))`},
	{"environments", `\begin{align} x &= 1 \\ y &= 2 \end{align}`, `maligned(x & eq 1 wide paren.l 1 paren.r #linebreak() y & eq 2 wide paren.l 2 paren.r)`},
	{"environments", `\begin{gathered} a = b \\ c = d + e \end{gathered}`, `maligned(a eq b #linebreak() c eq d plus e)`},
	{"environments", `\begin{split} f(x) &= x^2 + 2x + 1 \\ &= (x+1)^2 \end{split}`, `maligned(f paren.l x paren.r & eq x^(2) plus 2 x plus 1 #linebreak() & eq paren.l x plus 1 paren.r^(2))`},
	{"environments", `\begin{alignat}{2} x &= y &\quad& \text{by (1)} \\ z &= w && \text{by (2)} \end{alignat}`, `maligned(x & eq y & quad & mtext("by (1)") wide paren.l 1 paren.r #linebreak() z & eq w &  & mtext("by (2)") wide paren.l 2 paren.r)`},
	{"environments", `\left\{ \begin{aligned} 2x + y &= 5 \\ x - y &= 1 \end{aligned} \right.`, `lr(brace.l maligned(2 x plus y & eq 5 #linebreak() x minus y & eq 1))`},
	{"environments", `\begin{smallmatrix} a & b \\ c & d \end{smallmatrix}, \begin{pmatrix*}[r] -1 & 2 \\ 3 & -4 \end{pmatrix*}`, `script(mat(delim: #none, column-gap: #1em, row-gap: #0.4em, a, b; c, d)) comma mat(delim: "(", column-gap: #1em, row-gap: #0.4em, align: #right, minus 1, 2; 3, minus 4)`},
	{"environments", `\begin{CD} A @>f>> B \\ @VgVV @VVhV \\ C @>>k> D \end{CD}`, `maligned(A stretch(arrow.r, size: #(100% + 0.8em))^(f) B #linebreak() script(g) lr(arrow.b, size: #1.8em) wide lr(arrow.b, size: #1.8em) script(h) wide #linebreak() C stretch(arrow.r, size: #(100% + 0.8em))_(k) D)`},
	// Decorations.
	{"decorations", `\overbrace{a + b + c}^{\text{sum}}, \underbrace{x_1 + \cdots + x_n}_{n \text{ terms}}`, `overbrace(a plus b plus c, mtext("sum")) comma underbrace(x_(1) plus dots.h.c plus x_(n), n mtext("terms"))`},
	{"decorations", `\overset{!}{=}, \underset{x \to 0}{\lim}, \stackrel{\text{def}}{=}, \overset{\text{H}^+}{\longrightarrow}`, `limits(eq)^(excl) comma limits(lim)_(x arrow.r 0) comma limits(eq)^(mtext("def")) comma limits(arrow.r.long)^(mtext("H")^(plus))`},
	{"decorations", `\boxed{E = mc^2}, \fbox{text}, \cancel{x}, \bcancel{y}, \xcancel{z}, \sout{abc}`, `boxed(E eq m c^(2)) comma boxed(mtext("text")) comma cancel(x) comma cancel(y, inverted: #true) comma cancel(z, cross: #true) comma cancel(a b c, angle: #90deg)`},
	{"decorations", `\color{red} x + y, \textcolor{blue}{a} + \textcolor{#228b22}{b}, \colorbox{yellow}{c}, \red{d}, \fcolorbox{red}{white}{e}`, `mcolour(#rgb("#ff0000"), x plus y comma mcolour(#rgb("#0000ff"), a) plus mcolour(#rgb("#228b22"), b) comma shaded(#rgb("#ffff00"), mtext("c")) comma mcolour(#rgb("#df0030"), d) comma shaded(#rgb("#ffffff"), mtext("e"), framed: #true))`},
	{"decorations", `a \phantom{xx} b, \hphantom{x} c, \vphantom{\frac{1}{2}} d, \smash{y}, \mathrlap{z}, \mathclap{w}`, `a phantom(x x) b comma hphantom(x) c comma vphantom(frac(1, 2)) d comma y comma z comma w`},
	{"decorations", `E = mc^2 \tag{1}, \quad F = ma \tag*{(*)}`, `E eq m c^(2) wide paren.l mtext("1") paren.r comma quad F eq m a wide mtext("(*)")`},
	{"decorations", `\displaystyle\sum_{i=1}^n i, \textstyle\sum_{i=1}^n i, \scriptstyle x, {\large L}, {\small s}, {\Huge H}`, `display(sum_(i eq 1)^(n) i comma inline(sum_(i eq 1)^(n) i comma script(x comma msize(#1.2, L) comma msize(#0.9, s) comma msize(#2.488, H))))`},
	// Spacing.
	{"spacing", `a\,b\;c\:d\ e\quad f\qquad g\!h~i, a\thinspace b\medspace c\thickspace d\enspace e`, `a thin b thick c med d space e quad f wide g #h(-0.1667em) h space.nobreak i comma a thin b med c thick d space.en e`},
	{"spacing", `a \hspace{1em} b \hspace{2pt} c, a \kern1em b, a\mkern18mu b, a \negthinspace b, a \enskip b`, `a #h(1.0000em) b #h(0.2000em) c comma a #h(1.0000em) b comma a #h(1.0000em) b comma a #h(-0.1667em) b comma a space.en b`},
	// Binomials.
	{"binomials", `\binom{n}{k} = \frac{n!}{k!(n-k)!}, \dbinom{n}{2}, \tbinom{n}{3}, {n \brace k}, {n \brack k}, {a \atop b}`, `binom(n, k) eq frac(n excl, k excl paren.l n minus k paren.r excl) comma display(binom(n, 2)) comma inline(binom(n, 3)) comma mat(delim: "{", n; k) comma mat(delim: "[", n; k) comma mat(delim: #none, a; b)`},
	// Dots.
	{"dots", `1, 2, \ldots, n; \; a_1 + \cdots + a_n; \; \vdots \; \ddots; \; x_1, \dots, x_n; \; \dotsb \dotsc`, `1 comma 2 comma dots.h comma n semi thick a_(1) plus dots.h.c plus a_(n) semi thick dots.v thick dots.down semi thick x_(1) comma dots.h comma x_(n) semi thick dots.h.c dots.h`},
	// Other KaTeX commands.
	{"misc", `\bra{\psi}, \ket{\phi}, \braket{\psi|\phi}, \Bra{a}, \Ket{\frac{1}{2}}, \set{x | x > 0}, \Set{x | x > 0}`, `chevron.l psi class("normal", bar.v) comma class("normal", bar.v) phi.alt chevron.r comma chevron.l psi class("normal", bar.v) phi.alt chevron.r comma lr(chevron.l a bar.v) comma lr(bar.v frac(1, 2) chevron.r) comma brace.l thin x divides x gt 0 thin brace.r comma lr(brace.l thin x divides x gt 0 thin brace.r)`},
	{"misc", `\mathop{\mathrm{Res}}_{z=0}, a \mathbin{\#} b, a \mathrel{R} b, \mathord{+}`, `op(upright(R e s))_(z eq 0) comma a class("binary", hash) b comma a class("relation", R) b comma class("normal", plus)`},
	{"misc", `\newcommand{\RR}{\mathbb{R}} f: \RR \to \RR, \def\half{\frac{1}{2}} \half x, \let\eps\varepsilon \eps`, `f colon bb(R) arrow.r bb(R) comma frac(1, 2) x comma epsilon`},
	{"misc", `\href{https://example.org}{x}, \url{example.org}, \htmlClass{c}{y}, \TeX, \LaTeX, \KaTeX`, `x comma mtexttt("example.org") comma y comma mtext("TeX") comma mtext("LaTeX") comma mtext("KaTeX")`},
	{"misc", `\clubsuit \diamondsuit \heartsuit \spadesuit, \flat \sharp \natural, \bigstar, \blacksquare, \square, \lozenge, \maltese`, `suit.club suit.diamond.stroked suit.heart.stroked suit.spade comma flat sharp natural comma class("normal", "★") comma class("normal", "■") comma square.stroked comma lozenge.stroked comma "✠"`},
	{"misc", `\AA, \aa, \pounds 5, \yen 3, \textcircled{a}, \circledR, \textregistered`, `"Å" comma "å" comma "£" 5 comma "¥" 3 comma "ⓐ" comma trademark.registered comma trademark.registered`},
	{"misc", `\verb|a_b|, \text{a}\verb+c d+`, `mtexttt("a_b") comma mtext("a") mtexttt("c d")`},
	// Chemistry (mhchem, which the chat's KaTeX does not load).
	{"chemistry", `\ce{H2O}, \ce{CO2}, \ce{H2SO4}, \ce{C6H12O6}, \ce{CH3COOH}, \ce{Ca(OH)2}, \ce{[Fe(CN)6]^{3-}}`, `upright(H)_(2) upright(O) comma upright(C O)_(2) comma upright(H)_(2) upright(S O)_(4) comma upright(C)_(6) upright(H)_(12) upright(O)_(6) comma upright(C H)_(3) upright(C O O H) comma upright(C a) paren.l upright(O H) paren.r_(2) comma bracket.l upright(F e) paren.l upright(C N) paren.r_(6) bracket.r^("3−")`},
	{"chemistry", `\ce{2H2 + O2 -> 2H2O}`, `2 upright(H)_(2) plus upright(O)_(2) stretch(arrow.r, size: #(100% + 1.2em)) 2 upright(H)_(2) upright(O)`},
	{"chemistry", `\ce{N2 + 3H2 <=> 2NH3}`, `upright(N)_(2) plus 3 upright(H)_(2) stretch(harpoons.rtlb, size: #(100% + 1.2em)) 2 upright(N H)_(3)`},
	{"chemistry", `\ce{Na+ + Cl- -> NaCl}, \ce{Fe^{3+}}, \ce{SO4^2-}, \ce{Cu^2+(aq)}, \ce{NH4+}`, `upright(N a)^("+") plus upright(C l)^("−") stretch(arrow.r, size: #(100% + 1.2em)) upright(N a C l) comma upright(F e)^("3+") comma upright(S O)_(4)^("2−") comma upright(C u)^("2+") upright(paren.l a q paren.r) comma upright(N H)_(4)^("+")`},
	{"chemistry", `\ce{CaCO3(s) ->[\Delta] CaO(s) + CO2 ^}, \ce{Ag+ + Cl- -> AgCl v}`, `upright(C a C O)_(3) upright(paren.l s paren.r) stretch(arrow.r, size: #(100% + 1.2em))^(Delta) upright(C a O) upright(paren.l s paren.r) plus upright(C O)_(2) arrow.t comma upright(A g)^("+") plus upright(C l)^("−") stretch(arrow.r, size: #(100% + 1.2em)) upright(A g C l) arrow.b`},
	{"chemistry", `\ce{CuSO4*5H2O}, \ce{A ->[catalyst][300 K] B}, \ce{CH3-CH2-OH}, \ce{CH2=CH2}, \ce{HC#CH}`, `upright(C u S O)_(4) dot.op 5 upright(H)_(2) upright(O) comma upright(A) stretch(arrow.r, size: #(100% + 1.2em))^(upright(c a t a l y s t))_(300 thin upright(K)) upright(B) comma upright(C H)_(3) class("normal", minus) upright(C H)_(2) class("normal", minus) upright(O H) comma upright(C H)_(2) class("normal", eq) upright(C H)_(2) comma upright(H C) class("normal", equiv) upright(C H)`},
	{"chemistry", `\ce{^{14}_{6}C}, \ce{1/2 O2}, \pu{123 kJ/mol}, \ce{H3O+ + OH- <=>> 2H2O}`, `attach(upright(C), tl: "14", bl: "6") comma inline(frac(1, 2)) upright(O)_(2) comma 123 thin upright(k J) slash upright(m o l) comma upright(H)_(3) upright(O)^("+") plus upright(O H)^("−") stretch(harpoons.rtlb, size: #(100% + 1.2em)) 2 upright(H)_(2) upright(O)`},
	{"chemistry", `6\,\mathrm{CO_2} + 6\,\mathrm{H_2O} \xrightarrow{\text{light}} \mathrm{C_6H_{12}O_6} + 6\,\mathrm{O_2}`, `6 thin upright(C O_(2)) plus 6 thin upright(H_(2) O) stretch(arrow.r, size: #(100% + 0.8em))^(mtext("light")) upright(C_(6) H_(12) O_(6)) plus 6 thin upright(O_(2))`},
	{"chemistry", `\mathrm{H_2O \rightleftharpoons H^+ + OH^-}, \quad K_w = [\mathrm{H^+}][\mathrm{OH^-}] = 10^{-14}`, `upright(H_(2) O harpoons.rtlb H^(plus) plus O H^(minus)) comma quad K_(w) eq bracket.l upright(H^(plus)) bracket.r bracket.l upright(O H^(minus)) bracket.r eq 10^(minus 14)`},
	// Medicine.
	{"medicine", `\text{Dose (mg)} = \text{weight (kg)} \times 15\ \text{mg/kg}`, `mtext("Dose (mg)") eq mtext("weight (kg)") times 15 mtext("mg/kg")`},
	{"medicine", `\text{Rate (mL/h)} = \frac{\text{dose (mcg/kg/min)} \times \text{weight (kg)} \times 60}{\text{concentration (mcg/mL)}}`, `mtext("Rate (mL/h)") eq frac(mtext("dose (mcg/kg/min)") times mtext("weight (kg)") times 60, mtext("concentration (mcg/mL)"))`},
	{"medicine", `\mathrm{BMI} = \frac{\text{mass (kg)}}{\text{height (m)}^2} = \frac{70}{1.75^2} \approx 22.9\ \mathrm{kg/m^2}`, `upright(B M I) eq frac(mtext("mass (kg)"), mtext("height (m)")^(2)) eq frac(70, 1.75^(2)) approx 22.9 space upright(k g slash m^(2))`},
	{"medicine", `\mathrm{CrCl} = \frac{(140 - \text{age}) \times \text{weight (kg)}}{72 \times S_{\mathrm{Cr}}\ (\mathrm{mg/dL})} \times 0.85 \text{ (if female)}`, `upright(C r C l) eq frac(paren.l 140 minus mtext("age") paren.r times mtext("weight (kg)"), 72 times S_(upright(C r)) space paren.l upright(m g slash d L) paren.r) times 0.85 mtext("(if female)")`},
	{"medicine", `\mathrm{pH} = \mathrm{p}K_a + \log_{10} \frac{[\mathrm{A^-}]}{[\mathrm{HA}]}`, `upright(p H) eq upright(p) K_(a) plus log_(10) frac(bracket.l upright(A^(minus)) bracket.r, bracket.l upright(H A) bracket.r)`},
	{"medicine", `\mathrm{pH} = 6.1 + \log \left( \frac{[\mathrm{HCO_3^-}]}{0.03 \times P_{\mathrm{CO_2}}} \right)`, `upright(p H) eq 6.1 plus log lr(paren.l frac(bracket.l upright(H C O_(3)^(minus)) bracket.r, 0.03 times P_(upright(C O_(2)))) paren.r)`},
	{"medicine", `\mathrm{MAP} = \mathrm{DBP} + \tfrac{1}{3}(\mathrm{SBP} - \mathrm{DBP}), \quad \text{AG} = [\mathrm{Na^+}] - ([\mathrm{Cl^-}] + [\mathrm{HCO_3^-}])`, `upright(M A P) eq upright(D B P) plus inline(frac(1, 3)) paren.l upright(S B P) minus upright(D B P) paren.r comma quad mtext("AG") eq bracket.l upright(N a^(plus)) bracket.r minus paren.l bracket.l upright(C l^(minus)) bracket.r plus bracket.l upright(H C O_(3)^(minus)) bracket.r paren.r`},
	{"medicine", `\text{Corrected Ca} = \text{Ca}_{\text{measured}} + 0.8 \times (4.0 - \text{albumin})`, `mtext("Corrected Ca") eq mtext("Ca")_(mtext("measured")) plus 0.8 times paren.l 4.0 minus mtext("albumin") paren.r`},
	{"medicine", `\mathrm{QT_c} = \frac{\mathrm{QT}}{\sqrt{\mathrm{RR}}}, \quad V = 4\ \text{mL} \times \text{kg} \times \%\text{TBSA}`, `upright(Q T_(c)) eq frac(upright(Q T), sqrt(upright(R R))) comma quad V eq 4 mtext("mL") times mtext("kg") times percent mtext("TBSA")`},
	{"medicine", `\text{Sensitivity} = \frac{TP}{TP + FN} = \frac{90}{90 + 10} = 90\%`, `mtext("Sensitivity") eq frac(T P, T P plus F N) eq frac(90, 90 plus 10) eq 90 percent`},
	{"medicine", `\text{Specificity} = \frac{\text{TN}}{\text{TN} + \text{FP}}, \quad \text{PPV} = \frac{\text{TP}}{\text{TP} + \text{FP}}, \quad \mathrm{LR}^+ = \frac{\text{sens}}{1 - \text{spec}}`, `mtext("Specificity") eq frac(mtext("TN"), mtext("TN") plus mtext("FP")) comma quad mtext("PPV") eq frac(mtext("TP"), mtext("TP") plus mtext("FP")) comma quad upright(L R)^(plus) eq frac(mtext("sens"), 1 minus mtext("spec"))`},
	{"medicine", `\mathrm{NNT} = \frac{1}{\mathrm{ARR}} = \frac{1}{0.20 - 0.15} = 20`, `upright(N N T) eq frac(1, upright(A R R)) eq frac(1, 0.20 minus 0.15) eq 20`},
	{"medicine", `C(t) = C_0 e^{-kt}, \quad t_{1/2} = \frac{\ln 2}{k} \approx \frac{0.693\, V_d}{CL}`, `C paren.l t paren.r eq C_(0) e^(minus k t) comma quad t_(1 slash 2) eq frac(ln 2, k) approx frac(0.693 thin V_(d), C L)`},
	{"medicine", `\text{Loading dose} = \frac{C_{\text{target}} \times V_d}{F}, \quad \text{Osm} = 2[\mathrm{Na^+}] + \frac{\text{glucose}}{18} + \frac{\text{BUN}}{2.8}`, `mtext("Loading dose") eq frac(C_(mtext("target")) times V_(d), F) comma quad mtext("Osm") eq 2 bracket.l upright(N a^(plus)) bracket.r plus frac(mtext("glucose"), 18) plus frac(mtext("BUN"), 2.8)`},
	{"medicine", `P_A\mathrm{O_2} = F_i\mathrm{O_2}(P_{\text{atm}} - P_{\mathrm{H_2O}}) - \frac{P_a\mathrm{CO_2}}{0.8}`, `P_(A) upright(O_(2)) eq F_(i) upright(O_(2)) paren.l P_(mtext("atm")) minus P_(upright(H_(2) O)) paren.r minus frac(P_(a) upright(C O_(2)), 0.8)`},
	{"medicine", `\text{Maintenance fluid} = \begin{cases} 100\ \text{mL/kg/day} & \text{first } 10\ \text{kg} \\ 50\ \text{mL/kg/day} & \text{next } 10\ \text{kg} \\ 20\ \text{mL/kg/day} & \text{each kg above } 20 \end{cases}`, `mtext("Maintenance fluid") eq cases(100 mtext("mL/kg/day") & quad mtext("first") 10 mtext("kg"), 50 mtext("mL/kg/day") & quad mtext("next") 10 mtext("kg"), 20 mtext("mL/kg/day") & quad mtext("each kg above") 20)`},
	// Biochemistry.
	{"biochemistry", `v_0 = \frac{V_{\max}[S]}{K_m + [S]}`, `v_(0) eq frac(V_(max) bracket.l S bracket.r, K_(m) plus bracket.l S bracket.r)`},
	{"biochemistry", `\frac{1}{v_0} = \frac{K_m}{V_{\max}} \cdot \frac{1}{[S]} + \frac{1}{V_{\max}}`, `frac(1, v_(0)) eq frac(K_(m), V_(max)) dot.op frac(1, bracket.l S bracket.r) plus frac(1, V_(max))`},
	{"biochemistry", `E = E^\circ - \frac{RT}{nF} \ln Q, \quad \Delta G = \Delta G^\circ + RT \ln Q, \quad \Delta G^{\circ\prime} = -nF\Delta E^{\circ\prime}`, `E eq E^(compose) minus frac(R T, n F) ln Q comma quad Delta G eq Delta G^(compose) plus R T ln Q comma quad Delta G^(compose prime) eq minus n F Delta E^(compose prime)`},
	{"biochemistry", `E_{\mathrm{K^+}} = \frac{RT}{zF} \ln \frac{[\mathrm{K^+}]_o}{[\mathrm{K^+}]_i} \approx -90\ \mathrm{mV}`, `E_(upright(K^(plus))) eq frac(R T, z F) ln frac(bracket.l upright(K^(plus)) bracket.r_(o), bracket.l upright(K^(plus)) bracket.r_(i)) approx minus 90 space upright(m V)`},
	// Statistics.
	{"statistics", `\bar{x} = \frac{1}{n} \sum_{i=1}^{n} x_i, \quad s^2 = \frac{1}{n-1} \sum_{i=1}^{n} (x_i - \bar{x})^2`, `macron(x) eq frac(1, n) sum_(i eq 1)^(n) x_(i) comma quad s^(2) eq frac(1, n minus 1) sum_(i eq 1)^(n) paren.l x_(i) minus macron(x) paren.r^(2)`},
	{"statistics", `\text{95\% CI} = \bar{x} \pm 1.96 \frac{s}{\sqrt{n}}`, `mtext("95% CI") eq macron(x) plus.minus 1.96 frac(s, sqrt(n))`},
	{"statistics", `p < 0.05, \quad p = 0.003, \quad \alpha = 0.05, \quad 1 - \beta = 0.80, \quad H_0: \mu_1 = \mu_2`, `p lt 0.05 comma quad p eq 0.003 comma quad alpha eq 0.05 comma quad 1 minus beta eq 0.80 comma quad H_(0) colon mu_(1) eq mu_(2)`},
	{"statistics", `f(x) = \frac{1}{\sigma\sqrt{2\pi}} e^{-\frac{(x-\mu)^2}{2\sigma^2}}`, `f paren.l x paren.r eq frac(1, sigma sqrt(2 pi)) e^(minus frac(paren.l x minus mu paren.r^(2), 2 sigma^(2)))`},
	{"statistics", `z = \frac{x - \mu}{\sigma}, \quad t = \frac{\bar{x}_1 - \bar{x}_2}{\sqrt{\frac{s_1^2}{n_1} + \frac{s_2^2}{n_2}}}`, `z eq frac(x minus mu, sigma) comma quad t eq frac(macron(x)_(1) minus macron(x)_(2), sqrt(frac(s_(1)^(2), n_(1)) plus frac(s_(2)^(2), n_(2))))`},
	{"statistics", `\chi^2 = \sum \frac{(O_i - E_i)^2}{E_i}, \quad \mathrm{OR} = \frac{a/b}{c/d} = \frac{ad}{bc}`, `chi^(2) eq sum frac(paren.l O_(i) minus E_(i) paren.r^(2), E_(i)) comma quad upright(O R) eq frac(a slash b, c slash d) eq frac(a d, b c)`},
	{"statistics", `P(A \mid B) = \frac{P(B \mid A)\, P(A)}{P(B)}, \quad \mathbb{E}[X] = \sum_x x\, P(X = x), \quad \operatorname{Var}(X) = \mathbb{E}[X^2] - (\mathbb{E}[X])^2`, `P paren.l A divides B paren.r eq frac(P paren.l B divides A paren.r thin P paren.l A paren.r, P paren.l B paren.r) comma quad bb(E) bracket.l X bracket.r eq sum_(x) x thin P paren.l X eq x paren.r comma quad op(upright(V a r)) paren.l X paren.r eq bb(E) bracket.l X^(2) bracket.r minus paren.l bb(E) bracket.l X bracket.r paren.r^(2)`},
	{"statistics", `\hat{\beta} = (X^\top X)^{-1} X^\top y, \quad \hat{y} = \beta_0 + \beta_1 x + \varepsilon, \quad \varepsilon \sim \mathcal{N}(0, \sigma^2)`, `hat(beta) eq paren.l X^(top) X paren.r^(minus 1) X^(top) y comma quad hat(y) eq beta_(0) plus beta_(1) x plus epsilon comma quad epsilon tilde.op cal(N) paren.l 0 comma sigma^(2) paren.r`},
	// Physics.
	{"physics", `\vec{F} = m\vec{a}, \quad v = v_0 + at, \quad s = ut + \tfrac{1}{2}at^2, \quad v^2 = u^2 + 2as`, `arrow(F) eq m arrow(a) comma quad v eq v_(0) plus a t comma quad s eq u t plus inline(frac(1, 2)) a t^(2) comma quad v^(2) eq u^(2) plus 2 a s`},
	{"physics", `E_k = \frac{1}{2}mv^2, \quad E = mc^2, \quad p = \frac{h}{\lambda}, \quad E = h\nu`, `E_(k) eq frac(1, 2) m v^(2) comma quad E eq m c^(2) comma quad p eq frac(h, lambda) comma quad E eq h nu`},
	{"physics", `\nabla \cdot \mathbf{E} = \frac{\rho}{\varepsilon_0}, \quad \nabla \times \mathbf{B} = \mu_0 \mathbf{J} + \mu_0 \varepsilon_0 \frac{\partial \mathbf{E}}{\partial t}`, `nabla dot.op upright(bold(E)) eq frac(rho, epsilon_(0)) comma quad nabla times upright(bold(B)) eq mu_(0) upright(bold(J)) plus mu_(0) epsilon_(0) frac(partial upright(bold(E)), partial t)`},
	{"physics", `i\hbar \frac{\partial}{\partial t} \Psi(\mathbf{r}, t) = \hat{H} \Psi(\mathbf{r}, t)`, `i planck frac(partial, partial t) Psi paren.l upright(bold(r)) comma t paren.r eq hat(H) Psi paren.l upright(bold(r)) comma t paren.r`},
	{"physics", `\gamma = \frac{1}{\sqrt{1 - v^2/c^2}}, \quad F = G \frac{m_1 m_2}{r^2}, \quad g = 9.81\ \mathrm{m\,s^{-2}}`, `gamma eq frac(1, sqrt(1 minus v^(2) slash c^(2))) comma quad F eq G frac(m_(1) m_(2), r^(2)) comma quad g eq 9.81 space upright(m thin s^(minus 2))`},
	{"physics", `Q = \frac{\Delta P \pi r^4}{8 \eta L}, \quad PV = nRT, \quad R = 8.314\ \mathrm{J\,mol^{-1}\,K^{-1}}`, `Q eq frac(Delta P pi r^(4), 8 eta L) comma quad P V eq n R T comma quad R eq 8.314 space upright(J thin m o l^(minus 1) thin K^(minus 1))`},
	{"physics", `\oint \mathbf{B} \cdot d\mathbf{l} = \mu_0 I_{\text{enc}}, \quad \omega = 2\pi f, \quad T = 2\pi \sqrt{\frac{L}{g}}`, `integral.cont upright(bold(B)) dot.op d upright(bold(l)) eq mu_(0) I_(mtext("enc")) comma quad omega eq 2 pi f comma quad T eq 2 pi sqrt(frac(L, g))`},
}

func TestMathsCorpus(t *testing.T) {
	for _, c := range mathsCorpus {
		got := translateMaths(c.latex)
		if got != c.typst {
			t.Errorf("%s %q:\n got %s\nwant %s", c.category, c.latex, got, c.typst)
		}
		// Every command of the corpus is translated: none is shown as typed.
		if strings.Contains(got, `"\\`) {
			t.Errorf("%q leaves a command as typed: %s", c.latex, got)
		}
	}
}

// katexCommands are the commands and environments of the KaTeX the chat
// draws with (testdata/katex-commands.txt).
func katexCommands(t testing.TB) (commands, environments []string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/katex-commands.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "env "):
			environments = append(environments, strings.TrimPrefix(line, "env "))
		default:
			commands = append(commands, line)
		}
	}
	return commands, environments
}

// katexUses are each KaTeX command and environment in a formula: with
// arguments, as most take them.
func katexUses(t testing.TB) []string {
	commands, environments := katexCommands(t)
	var uses []string
	for _, name := range commands {
		uses = append(uses, `a \`+name+`{x}{y} b`)
	}
	for _, name := range environments {
		uses = append(uses, `\begin{`+name+`}{cc} a & b \\ c & d \end{`+name+`}`)
	}
	return uses
}

func TestEveryKaTeXCommandIsTranslated(t *testing.T) {
	for _, latex := range katexUses(t) {
		if got := translateMaths(latex); strings.Contains(got, `"\\`) {
			t.Errorf("%q is shown as typed: %s", latex, got)
		}
	}
}

// compileMaths typesets formulas as displayed maths and fails on any error
// or warning (a deprecated name works today and breaks at the next Typst).
func compileMaths(t *testing.T, formulas []string) {
	t.Helper()
	typesetter := realTypesetter(t)
	var doc strings.Builder
	doc.WriteString(template + "\n#show: answer.with(title: \"maths\", date: \"\")\n")
	for _, f := range formulas {
		doc.WriteString("$ " + f + " $\n")
	}
	cmd := exec.Command(typesetter.program, "compile", "--root", typesetter.empty, "--font-path", typesetter.fonts,
		"--ignore-system-fonts", "--ignore-embedded-fonts", "--package-path", typesetter.empty,
		"--package-cache-path", typesetter.empty, "--diagnostic-format", "short", "-", os.DevNull, "--format", "pdf")
	cmd.Stdin = strings.NewReader(doc.String())
	output, err := cmd.CombinedOutput()
	if err != nil || len(output) > 0 {
		t.Errorf("typst (%v):\n%s", err, clip(string(output), 4000))
	}
}

func TestMathsCorpusCompiles(t *testing.T) {
	var formulas []string
	for _, c := range mathsCorpus {
		formulas = append(formulas, c.typst)
	}
	compileMaths(t, formulas)
}

func TestEveryKaTeXCommandCompiles(t *testing.T) {
	var formulas []string
	for _, latex := range katexUses(t) {
		formulas = append(formulas, translateMaths(latex))
	}
	compileMaths(t, formulas)
}

// TestBareSymbols compiles every character bareSymbol lets through, where
// Typst's syntax would trip on one: inside a call, a script and a root.
func TestBareSymbols(t *testing.T) {
	var formulas []string
	for r := rune(0x80); r < 0x30000; r++ {
		if bareSymbol(r) {
			c := string(r)
			formulas = append(formulas, "frac(a "+c+" b, 2) x_("+c+") sqrt("+c+") lr(paren.l "+c+" paren.r)")
		}
	}
	compileMaths(t, formulas)
}
