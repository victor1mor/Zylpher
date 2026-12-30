package engine

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/domain"
)

// ContactTools belongs to the session reserved by BeginSend. Empty profile and avatar targets mean self.
type ContactTools interface {
	Details(context.Context, types.JID) (domain.ContactDetails, error)
	Blocked(context.Context, types.JID) (bool, error)
	Profile(context.Context, types.JID) (domain.ContactProfile, error)
	BusinessProfile(context.Context, types.JID) (domain.BusinessProfile, error)
	ResolveBusinessLink(context.Context, string) (domain.BusinessLink, error)
	Avatar(context.Context, types.JID) (domain.ContactAvatar, error)
	ResolveQR(context.Context, string) (domain.Contact, error)
	QR(context.Context) (string, error)
	RevokeQR(context.Context) (string, error)
	Privacy(context.Context) (domain.ContactPrivacy, error)
	SetPrivacy(context.Context, string, string) error
	SetName(context.Context, string) error
	SetAbout(context.Context, string, int) error
}

type contactTools struct {
	client    *whatsmeow.Client
	container *sqlstore.Container
}

func (p *WhatsAppPool) ContactTools(session domain.Session) (ContactTools, error) {
	w := p.existing(session.Name)
	if w == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return w.ContactTools(session)
}

func (w *WhatsApp) ContactTools(domain.Session) (ContactTools, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut || w.client == nil || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return nil, domain.ErrSessionNotWorking
	}
	return contactTools{w.client, w.container}, nil
}

var ErrContactForbidden = errors.New("contact operation forbidden")

func contactError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, whatsmeow.ErrProfilePictureNotSet), errors.Is(err, whatsmeow.ErrContactQRLinkNotFound), errors.Is(err, whatsmeow.ErrBusinessMessageLinkNotFound), errors.Is(err, whatsmeow.ErrIQNotFound):
		return domain.ErrNotFound
	case errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized), errors.Is(err, whatsmeow.ErrIQForbidden), errors.Is(err, whatsmeow.ErrIQNotAuthorized):
		return ErrContactForbidden
	case errors.Is(err, whatsmeow.ErrNotConnected), errors.Is(err, whatsmeow.ErrNotLoggedIn):
		return domain.ErrSessionNotWorking
	default:
		return domain.ErrRemoteFailure
	}
}

func (c contactTools) Details(ctx context.Context, jid types.JID) (domain.ContactDetails, error) {
	device := c.client.Store
	alt, err := device.GetAltJID(ctx, jid)
	if err != nil {
		return domain.ContactDetails{}, domain.ErrRemoteFailure
	}
	info, err := device.Contacts.GetContact(ctx, jid)
	if err != nil {
		return domain.ContactDetails{}, domain.ErrRemoteFailure
	}
	if !alt.IsEmpty() {
		parsed, err := ParseIndividualChat(alt.String())
		if err != nil || parsed != alt || parsed.Server == jid.Server {
			return domain.ContactDetails{}, domain.ErrRemoteFailure
		}
		if !info.Found {
			info, err = device.Contacts.GetContact(ctx, alt)
			if err != nil {
				return domain.ContactDetails{}, domain.ErrRemoteFailure
			}
		}
	} else if !info.Found {
		return domain.ContactDetails{}, domain.ErrNotFound
	}
	details := domain.ContactDetails{JID: jid.String(), FirstName: info.FirstName, FullName: info.FullName, PushName: info.PushName, BusinessName: info.BusinessName}
	for _, id := range []types.JID{jid, alt} {
		switch id.Server {
		case types.HiddenUserServer:
			details.LID = id.String()
		case types.DefaultUserServer:
			details.PhoneJID = id.String()
		}
	}
	return details, nil
}

func (c contactTools) Profile(ctx context.Context, jid types.JID) (domain.ContactProfile, error) {
	var result domain.ContactProfile
	if jid.IsEmpty() {
		// Read a persisted snapshot, as the live device's PushName changes during app state sync.
		device, err := c.container.GetDevice(ctx, c.client.Store.GetJID())
		if err != nil {
			return result, domain.ErrRemoteFailure
		}
		if device == nil {
			return result, domain.ErrSessionNotWorking
		}
		jid = device.GetJID().ToNonAD()
		result.PushName = device.PushName
	}
	profiles, err := c.client.GetUserInfo(ctx, []types.JID{jid})
	if err != nil {
		return domain.ContactProfile{}, contactError(err)
	}
	info, found := profiles[jid]
	if !found {
		return domain.ContactProfile{}, domain.ErrNotFound
	}
	result.JID = jid.String()
	result.About = info.Status
	result.PictureID = info.PictureID
	if info.VerifiedName != nil {
		result.VerifiedName = info.VerifiedName.Details.GetVerifiedName()
	}
	return result, nil
}

func (c contactTools) BusinessProfile(ctx context.Context, jid types.JID) (domain.BusinessProfile, error) {
	if jid.IsEmpty() {
		jid = c.client.Store.GetJID().ToNonAD()
		if jid.IsEmpty() {
			return domain.BusinessProfile{}, domain.ErrSessionNotWorking
		}
	}
	p, err := c.client.GetBusinessProfile(ctx, jid)
	if err != nil {
		return domain.BusinessProfile{}, contactError(err)
	}
	// Never attribute a different account's business details to the requested contact.
	if p == nil || p.JID != jid {
		return domain.BusinessProfile{}, domain.ErrRemoteFailure
	}
	result := domain.BusinessProfile{JID: jid.String(), Address: p.Address, Email: p.Email, TimeZone: p.BusinessHoursTimeZone}
	for _, cat := range p.Categories {
		result.Categories = append(result.Categories, domain.BusinessCategory{ID: cat.ID, Name: cat.Name})
	}
	for _, h := range p.BusinessHours {
		result.Hours = append(result.Hours, domain.BusinessHours{Day: h.DayOfWeek, Mode: h.Mode, Open: h.OpenTime, Close: h.CloseTime})
	}
	return result, nil
}

var businessLink = regexp.MustCompile(`^https://(?:wa\.me|api\.whatsapp\.com)/message/[a-zA-Z0-9_-]{1,128}$`)

func (c contactTools) ResolveBusinessLink(ctx context.Context, link string) (domain.BusinessLink, error) {
	if !businessLink.MatchString(link) {
		return domain.BusinessLink{}, domain.ErrInvalidInput
	}
	target, err := c.client.ResolveBusinessMessageLink(ctx, link)
	if err != nil {
		return domain.BusinessLink{}, contactError(err)
	}
	if target == nil {
		return domain.BusinessLink{}, domain.ErrRemoteFailure
	}
	jid, err := ParseIndividualChat(target.JID.String())
	if err != nil || jid != target.JID {
		return domain.BusinessLink{}, domain.ErrRemoteFailure
	}
	return domain.BusinessLink{JID: jid.String(), Name: target.PushName, VerifiedName: target.VerifiedName, Draft: target.Message}, nil
}

func (c contactTools) Avatar(ctx context.Context, jid types.JID) (domain.ContactAvatar, error) {
	if jid.IsEmpty() {
		jid = c.client.Store.GetJID().ToNonAD()
	}
	if jid.IsEmpty() {
		return domain.ContactAvatar{}, domain.ErrSessionNotWorking
	}
	photo, err := c.client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{})
	if err != nil {
		return domain.ContactAvatar{}, contactError(err)
	}
	return contactAvatar(photo)
}

func contactAvatar(photo *types.ProfilePictureInfo) (domain.ContactAvatar, error) {
	if photo == nil || photo.ID == "" {
		return domain.ContactAvatar{}, domain.ErrRemoteFailure
	}
	u, err := url.Parse(photo.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return domain.ContactAvatar{}, domain.ErrRemoteFailure
	}
	host := strings.ToLower(u.Hostname())
	if !strings.HasSuffix(host, ".whatsapp.net") && !strings.HasSuffix(host, ".whatsapp.com") && !strings.HasSuffix(host, ".fbcdn.net") {
		return domain.ContactAvatar{}, domain.ErrRemoteFailure
	}
	return domain.ContactAvatar{ID: photo.ID, URL: photo.URL}, nil
}

var contactLink = regexp.MustCompile(`^https://(?:wa\.me|api\.whatsapp\.com)/qr/[a-zA-Z0-9_-]{1,128}$`)

func (c contactTools) ResolveQR(ctx context.Context, link string) (domain.Contact, error) {
	if !contactLink.MatchString(link) {
		return domain.Contact{}, domain.ErrInvalidInput
	}
	target, err := c.client.ResolveContactQRLink(ctx, link)
	if err != nil {
		return domain.Contact{}, contactError(err)
	}
	if target == nil || target.Type != "contact" {
		return domain.Contact{}, domain.ErrRemoteFailure
	}
	jid, err := ParseIndividualChat(target.JID.String())
	if err != nil {
		return domain.Contact{}, domain.ErrRemoteFailure
	}
	return domain.Contact{JID: jid.String(), Name: target.PushName}, nil
}

func (c contactTools) QR(ctx context.Context) (string, error) {
	return c.contactQR(ctx, false)
}

func (c contactTools) contactQR(ctx context.Context, revoke bool) (string, error) {
	code, err := c.client.GetContactQRLink(ctx, revoke)
	if err != nil {
		return "", contactError(err)
	}
	link := whatsmeow.ContactQRLinkPrefix + code
	if !contactLink.MatchString(link) {
		return "", domain.ErrRemoteFailure
	}
	return link, nil
}

func (c contactTools) RevokeQR(ctx context.Context) (string, error) {
	before, err := c.QR(ctx)
	if err != nil {
		return "", err
	}
	link, err := c.contactQR(ctx, true)
	if err != nil {
		return "", err
	}
	after, err := c.QR(ctx)
	if err != nil || after == before || after != link {
		return "", domain.ErrRemoteFailure
	}
	return after, nil
}

func (c contactTools) Blocked(ctx context.Context, jid types.JID) (bool, error) {
	store := c.client.Store
	if jid == store.GetJID().ToNonAD() || jid == store.GetLID().ToNonAD() {
		return false, domain.ErrInvalidInput
	}
	// GetBlocklist silently skips malformed items. Validate the same reply
	// before reporting a negative result, without returning anyone else's JID.
	raw := c.client.DangerousInternals()
	reply, err := raw.SendIQ(ctx, whatsmeow.DangerousInfoQuery{Namespace: "blocklist", Type: "get", To: types.ServerJID})
	if err != nil {
		return false, contactError(err)
	}
	if reply == nil || len(reply.GetChildrenByTag("list")) != 1 {
		return false, domain.ErrRemoteFailure
	}
	list := reply.GetChildByTag("list")
	if _, ok := list.Content.([]waBinary.Node); !ok && list.Content != nil {
		return false, domain.ErrRemoteFailure
	}
	blocks, _ := raw.ParseBlocklist(&list)
	children := list.GetChildren()
	if len(children) != len(blocks.Items) {
		return false, domain.ErrRemoteFailure
	}
	alt, err := store.GetAltJID(ctx, jid)
	if err != nil {
		return false, domain.ErrRemoteFailure
	}
	ambiguous := false
	for i, item := range blocks.Items {
		_, hasPhone := children[i].Attrs["pn_jid"]
		lid, err := ParseIndividualChat(item.LID.String())
		if children[i].Tag != "item" || err != nil || lid != item.LID || lid.Server != types.HiddenUserServer {
			return false, domain.ErrRemoteFailure
		}
		if hasPhone {
			pn, err := ParseIndividualChat(item.PN.String())
			if err != nil || pn != item.PN || pn.Server != types.DefaultUserServer {
				return false, domain.ErrRemoteFailure
			}
		}
		if !hasPhone && !item.PN.IsEmpty() {
			return false, domain.ErrRemoteFailure
		}
		if item.PN.IsEmpty() && jid.Server == types.DefaultUserServer && alt.IsEmpty() {
			ambiguous = true
		}
	}
	if blocks.IsBlocked(jid) || (!alt.IsEmpty() && blocks.IsBlocked(alt)) {
		return true, nil
	}
	if ambiguous {
		return false, domain.ErrConflict
	}
	return false, nil
}

func (c contactTools) Privacy(ctx context.Context) (domain.ContactPrivacy, error) {
	settings, err := c.client.TryFetchPrivacySettings(ctx, true)
	if err != nil {
		return domain.ContactPrivacy{}, contactError(err)
	}
	if settings == nil || *settings == (types.PrivacySettings{}) {
		return domain.ContactPrivacy{}, domain.ErrRemoteFailure
	}
	return domain.ContactPrivacy{
		GroupAdd: string(settings.GroupAdd), LastSeen: string(settings.LastSeen), Status: string(settings.Status),
		Profile: string(settings.Profile), ReadReceipts: string(settings.ReadReceipts), CallAdd: string(settings.CallAdd),
		Online: string(settings.Online), Messages: string(settings.Messages), Defense: string(settings.Defense), Stickers: string(settings.Stickers),
	}, nil
}

// Only scalar choices that can be confirmed via a fresh read. Never replace
// a contact exception list, an unknown value or a missing setting.
func privacyField(p domain.ContactPrivacy, field string) (types.PrivacySettingType, string, []string) {
	switch field {
	case "group_add":
		return types.PrivacySettingTypeGroupAdd, p.GroupAdd, []string{"all", "contacts", "none"}
	case "last_seen":
		return types.PrivacySettingTypeLastSeen, p.LastSeen, []string{"all", "contacts", "none"}
	case "profile":
		return types.PrivacySettingTypeProfile, p.Profile, []string{"all", "contacts", "none"}
	case "read_receipts":
		return types.PrivacySettingTypeReadReceipts, p.ReadReceipts, []string{"all", "none"}
	case "online":
		return types.PrivacySettingTypeOnline, p.Online, []string{"all", "match_last_seen"}
	case "call_add":
		return types.PrivacySettingTypeCallAdd, p.CallAdd, []string{"all", "known"}
	case "messages":
		return types.PrivacySettingTypeMessages, p.Messages, []string{"all", "contacts"}
	case "stickers":
		return types.PrivacySettingTypeStickers, p.Stickers, []string{"contacts", "none"}
	default:
		return "", "", nil
	}
}

func (c contactTools) SetPrivacy(ctx context.Context, field, value string) error {
	name, _, allowed := privacyField(domain.ContactPrivacy{}, field)
	if !slices.Contains(allowed, value) {
		return domain.ErrInvalidInput
	}
	settings, err := c.Privacy(ctx)
	if err != nil {
		return err
	}
	_, before, _ := privacyField(settings, field)
	if !slices.Contains(allowed, before) {
		return domain.ErrConflict
	}
	if before == value {
		return nil
	}
	if _, err := c.client.SetPrivacySetting(ctx, name, types.PrivacySetting(value)); err != nil {
		return contactError(err)
	}
	// The setter updates a local cache even if the setting did not stick.
	settings, err = c.Privacy(ctx)
	_, after, _ := privacyField(settings, field)
	if err != nil || after != value {
		return domain.ErrRemoteFailure
	}
	return nil
}

func (c contactTools) SetName(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 25 {
		return domain.ErrInvalidInput
	}
	return contactError(c.client.SendAppState(ctx, appstate.BuildSettingPushName(name)))
}

func (c contactTools) SetAbout(ctx context.Context, text string, seconds int) error {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 139 || seconds < 1 || seconds > 7*24*60*60 {
		return domain.ErrInvalidInput
	}
	input := types.SetStatusInput{Text: &text}
	input.Duration.Duration = time.Duration(seconds) * time.Second
	if err := c.client.SetStatusMessage(ctx, input); err != nil {
		return contactError(err)
	}
	// The library does not inspect the mutation result. Confirm the visible text before acknowledging.
	profile, err := c.Profile(ctx, types.EmptyJID)
	if err != nil || profile.About != text {
		return domain.ErrRemoteFailure
	}
	return nil
}
