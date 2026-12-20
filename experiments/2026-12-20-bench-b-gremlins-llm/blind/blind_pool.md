# Anonymized Mutation Diff Pool (Experiment B)

## B01 · golang-jwt/jwt · `validator.go`

```diff
diff --git a/validator.go b/validator.go
index 1624640..0592934 100644
--- a/validator.go
+++ b/validator.go
@@ -183,5 +183,5 @@ func (v *Validator) verifyExpiresAt(claims Claims, cmp time.Time, required bool)
 	}
 
-	return errorIfFalse(cmp.Before((exp.Time).Add(+v.leeway)), fmt.Errorf("%w by %s", ErrTokenExpired, cmp.Sub(exp.Time).Truncate(time.Second)))
+	return errorIfFalse(cmp.Before((exp.Time).Add(-v.leeway)), fmt.Errorf("%w by %s", ErrTokenExpired, cmp.Sub(exp.Time).Truncate(time.Second)))
 }
```

## B02 · spf13/cast · `number.go`

```diff
diff --git a/number.go b/number.go
index 76e970c..bfbe528 100644
--- a/number.go
+++ b/number.go
@@ -201,5 +201,5 @@ func toUnsignedNumber[T Number](i any) (T, bool, bool) {
 		return s, true, true
 	case int:
-		if s < 0 {
+		if s <= 0 {
 			return 0, false, false
 		}
```

## B03 · Masterminds/semver · `version.go`

```diff
diff --git a/version.go b/version.go
index 84544f4..adeceb0 100644
--- a/version.go
+++ b/version.go
@@ -248,5 +248,5 @@ func NewVersion(v string) (*Version, error) {
 
 	if sv.metadata != "" {
-		if err = validateMetadata(sv.metadata); err != nil {
+		if err = validateMetadata(sv.metadata); err == nil {
 			return nil, err
 		}
```

## B04 · Masterminds/semver · `constraints.go`

```diff
diff --git a/constraints.go b/constraints.go
index e8353bc..2cb69c4 100644
--- a/constraints.go
+++ b/constraints.go
@@ -466,5 +466,5 @@ func constraintLessThanEqual(v *Version, c *constraint, includePre bool) (bool,
 
 	if !c.dirty {
-		eq = v.Compare(c.con) <= 0
+		eq = v.Compare(c.con) < 0
 		if eq {
 			return true, nil
```

## B05 · sony/gobreaker · `gobreaker.go`

```diff
diff --git a/gobreaker.go b/gobreaker.go
index 7503a27..19a7289 100644
--- a/gobreaker.go
+++ b/gobreaker.go
@@ -314,5 +314,5 @@ func (cb *CircuitBreaker) onSuccess(state State, now time.Time) {
 	case StateHalfOpen:
 		cb.counts.onSuccess()
-		if cb.counts.ConsecutiveSuccesses >= cb.maxRequests {
+		if cb.counts.Requests >= cb.maxRequests {
 			cb.setState(StateClosed, now)
 		}
```

## B06 · golang-jwt/jwt · `validator.go`

```diff
diff --git a/validator.go b/validator.go
index 1624640..01d51c7 100644
--- a/validator.go
+++ b/validator.go
@@ -123,5 +123,5 @@ func (v *Validator) Validate(claims Claims) error {
 	// Check issued-at if the option is enabled
 	if v.verifyIat {
-		if err = v.verifyIssuedAt(claims, now, false); err != nil {
+		if err = v.verifyIssuedAt(claims, now, true); err != nil {
 			errs = append(errs, err)
 		}
```

## B07 · golang-jwt/jwt · `validator.go`

```diff
diff --git a/validator.go b/validator.go
index 1624640..0f57797 100644
--- a/validator.go
+++ b/validator.go
@@ -137,5 +137,5 @@ func (v *Validator) Validate(claims Claims) error {
 	// If we have an expected issuer, we also require the issuer claim
 	if v.expectedIss != "" {
-		if err = v.verifyIssuer(claims, v.expectedIss, true); err != nil {
+		if err = v.verifyIssuer(claims, v.expectedIss, true); err == nil {
 			errs = append(errs, err)
 		}
```

## B08 · golang-jwt/jwt · `parser.go`

```diff
diff --git a/parser.go b/parser.go
index 35948d3..6fd1f54 100644
--- a/parser.go
+++ b/parser.go
@@ -243,5 +243,5 @@ func (p *Parser) DecodeSegment(seg string) ([]byte, error) {
 	if p.decodePaddingAllowed {
 		if l := len(seg) % 4; l > 0 {
-			seg += strings.Repeat("=", 4-l)
+			seg += strings.Repeat("=", l)
 		}
 		encoding = base64.URLEncoding
```

## B09 · Masterminds/semver · `version.go`

```diff
diff --git a/version.go b/version.go
index 84544f4..fd2e089 100644
--- a/version.go
+++ b/version.go
@@ -513,5 +513,5 @@ func (v Version) IncMajorE() (Version, error) {
 func (v Version) SetPrerelease(prerelease string) (Version, error) {
 	vNext := v
-	if len(prerelease) > 0 {
+	if len(prerelease) >= 0 {
 		if err := validatePrerelease(prerelease); err != nil {
 			return vNext, err
```

## B10 · spf13/cast · `number.go`

```diff
diff --git a/number.go b/number.go
index 76e970c..de39082 100644
--- a/number.go
+++ b/number.go
@@ -510,5 +510,5 @@ func ToUint8E(i any) (uint8, error) {
 func trimZeroDecimal(s string) string {
 	var foundZero bool
-	for i := len(s); i > 0; i-- {
+	for i := len(s); i >= 0; i-- {
 		switch s[i-1] {
 		case '.':
```

## B11 · spf13/cast · `number.go`

```diff
diff --git a/number.go b/number.go
index 76e970c..0bffc71 100644
--- a/number.go
+++ b/number.go
@@ -341,5 +341,5 @@ func toUnsignedNumberE[T Number](i any, parseFn func(string) (T, error)) (T, err
 	default:
 		if i, ok := resolveAlias(i); ok {
-			return toUnsignedNumberE(i, parseFn)
+			return toNumberE(i, parseFn)
 		}
```

## B12 · sony/gobreaker · `gobreaker.go`

```diff
diff --git a/gobreaker.go b/gobreaker.go
index 7503a27..a1f6528 100644
--- a/gobreaker.go
+++ b/gobreaker.go
@@ -296,5 +296,5 @@ func (cb *CircuitBreaker) afterRequest(before uint64, success bool) {
 
 	now := time.Now()
-	state, generation := cb.currentState(now)
+	state, generation := cb.state, cb.generation
 	if generation != before {
 		return
```

## B13 · golang-jwt/jwt · `validator.go`

```diff
diff --git a/validator.go b/validator.go
index 1624640..f445478 100644
--- a/validator.go
+++ b/validator.go
@@ -144,5 +144,5 @@ func (v *Validator) Validate(claims Claims) error {
 	// If we have an expected subject, we also require the subject claim
 	if v.expectedSub != "" {
-		if err = v.verifySubject(claims, v.expectedSub, true); err != nil {
+		if err = v.verifySubject(claims, v.expectedSub, true); err == nil {
 			errs = append(errs, err)
 		}
```

## B14 · Masterminds/semver · `version.go`

```diff
diff --git a/version.go b/version.go
index 84544f4..fcf9928 100644
--- a/version.go
+++ b/version.go
@@ -242,5 +242,5 @@ func NewVersion(v string) (*Version, error) {
 
 	if sv.pre != "" {
-		if err = validatePrerelease(sv.pre); err != nil {
+		if err = validatePrerelease(sv.pre); err == nil {
 			return nil, err
 		}
```

## B15 · golang-jwt/jwt · `validator.go`

```diff
diff --git a/validator.go b/validator.go
index 1624640..98113e1 100644
--- a/validator.go
+++ b/validator.go
@@ -204,5 +204,5 @@ func (v *Validator) verifyIssuedAt(claims Claims, cmp time.Time, required bool)
 	}
 
-	return errorIfFalse(!cmp.Before(iat.Add(-v.leeway)), ErrTokenUsedBeforeIssued)
+	return errorIfFalse(!cmp.Before(iat.Add(+v.leeway)), ErrTokenUsedBeforeIssued)
 }
```

## B16 · Masterminds/semver · `constraints.go`

```diff
diff --git a/constraints.go b/constraints.go
index e8353bc..5a1a61b 100644
--- a/constraints.go
+++ b/constraints.go
@@ -363,5 +363,5 @@ func constraintNotEqual(v *Version, c *constraint, includePre bool) (bool, error
 		} else if c.patchDirty {
 			// Need to handle prereleases if present
-			if v.Prerelease() != "" || c.con.Prerelease() != "" {
+			if v.Prerelease() == "" || c.con.Prerelease() != "" {
 				eq := comparePrerelease(v.Prerelease(), c.con.Prerelease()) != 0
 				if eq {
```

## B17 · bmatcuk/doublestar · `match.go`

```diff
diff --git a/match.go b/match.go
index 58dbd73..37327c8 100644
--- a/match.go
+++ b/match.go
@@ -301,5 +301,4 @@ MATCH:
 		if doublestarPatternBacktrack >= 0 {
 			// `**` backtrack, advance `name` past next separator
-			nameIdx = doublestarNameBacktrack
 			for nameIdx < nameLen {
 				nameRune, nameRuneLen := utf8.DecodeRuneInString(name[nameIdx:])
```

## B18 · golang-jwt/jwt · `token.go`

```diff
diff --git a/token.go b/token.go
index 1d35cb7..9e980e9 100644
--- a/token.go
+++ b/token.go
@@ -89,5 +89,5 @@ func (t *Token) SignedString(key any) (string, error) {
 	}
 
-	t.Signature = sig
+	t.Signature = append(t.Signature, sig...)
 
 	return sstr + "." + t.EncodeSegment(sig), nil
```

## B19 · golang-jwt/jwt · `validator.go`

```diff
diff --git a/validator.go b/validator.go
index 1624640..2c8768d 100644
--- a/validator.go
+++ b/validator.go
@@ -225,5 +225,5 @@ func (v *Validator) verifyNotBefore(claims Claims, cmp time.Time, required bool)
 	}
 
-	return errorIfFalse(!cmp.Before(nbf.Add(-v.leeway)), ErrTokenNotValidYet)
+	return errorIfFalse(cmp.After(nbf.Add(-v.leeway)), ErrTokenNotValidYet)
 }
```

## B20 · Masterminds/semver · `constraints.go`

```diff
diff --git a/constraints.go b/constraints.go
index e8353bc..50ca6df 100644
--- a/constraints.go
+++ b/constraints.go
@@ -501,5 +501,5 @@ func constraintTilde(v *Version, c *constraint, includePre bool) (bool, error) {
 	// ~0.0.0 is a special case where all constraints are accepted. It's
 	// equivalent to >= 0.0.0.
-	if c.con.Major() == 0 && c.con.Minor() == 0 && c.con.Patch() == 0 &&
+	if c.con.Major() == 0 && c.con.Minor() == 0 || c.con.Patch() == 0 &&
 		!c.minorDirty && !c.patchDirty {
 		return true, nil
```

## B21 · golang-jwt/jwt · `validator.go`

```diff
diff --git a/validator.go b/validator.go
index 1624640..0388ae4 100644
--- a/validator.go
+++ b/validator.go
@@ -243,5 +243,5 @@ func (v *Validator) verifyAudience(claims Claims, cmp []string, expectAllAud boo
 	// Check that aud exists and is not empty. We only require the aud claim
 	// if we expect at least one audience to be present.
-	if len(aud) == 0 || len(aud) == 1 && aud[0] == "" {
+	if len(aud) == 0 || len(aud) != 1 && aud[0] == "" {
 		required := len(v.expectedAud) > 0
 		return errorIfRequired(required, "aud")
```

## B22 · Masterminds/semver · `version.go`

```diff
diff --git a/version.go b/version.go
index 84544f4..16599ca 100644
--- a/version.go
+++ b/version.go
@@ -168,8 +168,5 @@ func StrictNewVersion(v string) (*Version, error) {
 	}
 
-	sv.patch, err = strconv.ParseUint(parts[2], 10, 64)
-	if err != nil {
-		return nil, err
-	}
+	sv.patch, _ = strconv.ParseUint(parts[2], 10, 64)
 
 	return sv, nil
```

## B23 · bmatcuk/doublestar · `match.go`

```diff
diff --git a/match.go b/match.go
index 58dbd73..6d02d41 100644
--- a/match.go
+++ b/match.go
@@ -384,5 +384,5 @@ func isZeroLengthPattern(pattern string, separator rune, validate bool) (ret boo
 			commaIdx += patIdx
 
-			ret, err = isZeroLengthPattern(pattern[patIdx:commaIdx]+pattern[closingIdx+1:], separator, validate)
+			ret, err = isZeroLengthPattern(pattern[patIdx:commaIdx], separator, validate)
 			if ret || err != nil {
 				return
```
