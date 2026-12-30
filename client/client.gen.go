// Code generated from openapi.json by genclient. DO NOT EDIT.

package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type GetHealthResponse struct {
	Status string `json:"status"`
}

type Session struct {
	CreatedAt time.Time `json:"created_at"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateSessionRequest struct {
	Name string `json:"name"`
}

type RejectCallRequest struct {
	From string `json:"from"`
	ID   string `json:"id"`
}

type Channel struct {
	Description string  `json:"description"`
	Jid         string  `json:"jid"`
	Mute        *string `json:"mute,omitempty"`
	Name        string  `json:"name"`
	Role        *string `json:"role,omitempty"`
	State       string  `json:"state"`
	Subscribers int64   `json:"subscribers"`
	Verified    bool    `json:"verified"`
}

type CreateChannelRequest struct {
	Description *string `json:"description,omitempty"`
	Name        string  `json:"name"`
}

type PreviewChannelRequest struct {
	Invite string `json:"invite"`
}

type ListChannelMessagesParams struct {
	Limit  int64
	Before int64
}

type ChannelReactionCount struct {
	Count int64  `json:"count"`
	Emoji string `json:"emoji"`
}

type ChannelMessage struct {
	Caption   *string                `json:"caption,omitempty"`
	Forwards  int64                  `json:"forwards"`
	ID        *string                `json:"id,omitempty"`
	MediaKind *string                `json:"media_kind,omitempty"`
	Reactions []ChannelReactionCount `json:"reactions"`
	ServerID  int64                  `json:"server_id"`
	Text      *string                `json:"text,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	Type      *string                `json:"type,omitempty"`
	Views     int64                  `json:"views"`
}

type PostChannelTextRequest struct {
	Text string `json:"text"`
}

type ChannelPost struct {
	ID       string `json:"id"`
	ServerID *int64 `json:"server_id,omitempty"`
}

type EditChannelTextRequest struct {
	Text string `json:"text"`
}

type ReactToChannelMessageRequest struct {
	Emoji string `json:"emoji"`
}

type SetChannelMuteRequest struct {
	Muted bool `json:"muted"`
}

type ListChannelUpdatesParams struct {
	Limit int64
	After int64
}

type Chat struct {
	Archived           *bool     `json:"archived,omitempty"`
	Jid                string    `json:"jid"`
	LastMessageAt      time.Time `json:"last_message_at"`
	LocalAlert         *bool     `json:"local_alert,omitempty"`
	LocalFavorite      *bool     `json:"local_favorite,omitempty"`
	LocalLists         *[]string `json:"local_lists,omitempty"`
	LocalUnreadCount   *int64    `json:"local_unread_count,omitempty"`
	MarkedUnreadAtSync *bool     `json:"marked_unread_at_sync,omitempty"`
	Muted              *bool     `json:"muted,omitempty"`
	Pinned             *bool     `json:"pinned,omitempty"`
	UnreadAtSync       *int64    `json:"unread_at_sync,omitempty"`
}

type SetChatArchivedRequest struct {
	Archived bool   `json:"archived"`
	Chat     string `json:"chat"`
}

type SetDisappearingTimerRequest struct {
	Chat    string `json:"chat"`
	Seconds int64  `json:"seconds"`
}

type ChangeChatRequest struct {
	Action  string  `json:"action"`
	Chat    string  `json:"chat"`
	Enabled bool    `json:"enabled"`
	ID      *string `json:"id,omitempty"`
	List    *string `json:"list,omitempty"`
	Sender  *string `json:"sender,omitempty"`
}

type RequestHistoryResponse struct {
	Limit     int64  `json:"limit"`
	RequestID string `json:"request_id"`
	Status    string `json:"status"`
}

type ListTextHistoryParams struct {
	Download    bool
	LocalPinned bool
	Search      string
	Cursor      string
	From        string
	To          string
}

type ReceivedText struct {
	Edited      *bool     `json:"edited,omitempty"`
	From        string    `json:"from"`
	FromMe      *bool     `json:"from_me,omitempty"`
	ID          string    `json:"id"`
	Kind        *string   `json:"kind,omitempty"`
	LocalPinned *bool     `json:"local_pinned,omitempty"`
	MediaID     *string   `json:"media_id,omitempty"`
	MediaSha256 *string   `json:"media_sha256,omitempty"`
	Text        string    `json:"text"`
	Timestamp   time.Time `json:"timestamp"`
}

type TextHistoryPage struct {
	Items      []ReceivedText `json:"items"`
	NextCursor *string        `json:"next_cursor,omitempty"`
}

type PollTally struct {
	AllowAddOption      *bool      `json:"allow_add_option,omitempty"`
	CloseAt             *time.Time `json:"close_at,omitempty"`
	Closed              bool       `json:"closed"`
	Counts              []int64    `json:"counts"`
	EndTime             *int64     `json:"end_time,omitempty"`
	HideParticipantName *bool      `json:"hide_participant_name,omitempty"`
	MaxSelections       int64      `json:"max_selections"`
	Options             []string   `json:"options"`
	PollID              string     `json:"poll_id"`
	Question            string     `json:"question"`
	Voters              int64      `json:"voters"`
}

type ClosePollTallyRequest struct {
	CloseAt *string `json:"close_at,omitempty"`
}

type Group struct {
	Jid  string `json:"jid"`
	Name string `json:"name"`
}

type CreateCommunityRequest struct {
	Name string `json:"name"`
}

type CommunityGroup struct {
	Announcements bool   `json:"announcements"`
	Jid           string `json:"jid"`
	Name          string `json:"name"`
}

type Community struct {
	AdminConfirmed bool             `json:"admin_confirmed"`
	Description    string           `json:"description"`
	Jid            string           `json:"jid"`
	Name           string           `json:"name"`
	Subgroups      []CommunityGroup `json:"subgroups"`
}

type CreateCommunityGroupRequest struct {
	Name string `json:"name"`
}

type Contact struct {
	Jid  string  `json:"jid"`
	Name *string `json:"name,omitempty"`
}

type ResolveBusinessLinkRequest struct {
	Link string `json:"link"`
}

type BusinessLink struct {
	Draft        *string `json:"draft,omitempty"`
	Jid          string  `json:"jid"`
	Name         *string `json:"name,omitempty"`
	VerifiedName *string `json:"verified_name,omitempty"`
}

type ResolveContactQRRequest struct {
	Link string `json:"link"`
}

type SearchContactsRequest struct {
	Limit *int64 `json:"limit,omitempty"`
	Query string `json:"query"`
}

type GetContactResponse struct {
	BusinessName *string `json:"business_name,omitempty"`
	FirstName    *string `json:"first_name,omitempty"`
	FullName     *string `json:"full_name,omitempty"`
	Jid          string  `json:"jid"`
	Lid          *string `json:"lid,omitempty"`
	PhoneJid     *string `json:"phone_jid,omitempty"`
	PushName     *string `json:"push_name,omitempty"`
}

type GetContactAvatarResponse struct {
	ID  string `json:"id"`
	Url string `json:"url"`
}

type IsContactBlockedResponse struct {
	Blocked bool `json:"blocked"`
}

type BusinessProfileCategories struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type BusinessProfileHours struct {
	Close *string `json:"close,omitempty"`
	Day   string  `json:"day"`
	Mode  string  `json:"mode"`
	Open  *string `json:"open,omitempty"`
}

type BusinessProfile struct {
	Address    *string                      `json:"address,omitempty"`
	Categories *[]BusinessProfileCategories `json:"categories,omitempty"`
	Email      *string                      `json:"email,omitempty"`
	Hours      *[]BusinessProfileHours      `json:"hours,omitempty"`
	Jid        string                       `json:"jid"`
	TimeZone   *string                      `json:"time_zone,omitempty"`
}

type GetContactProfileResponse struct {
	About        *string `json:"about,omitempty"`
	Jid          string  `json:"jid"`
	PictureID    *string `json:"picture_id,omitempty"`
	PushName     *string `json:"push_name,omitempty"`
	VerifiedName *string `json:"verified_name,omitempty"`
}

type CreateGroupRequest struct {
	HistorySharing *string `json:"history_sharing,omitempty"`
	Name           string  `json:"name"`
	Participant    string  `json:"participant"`
}

type CreatedGroup struct {
	Jid              string `json:"jid"`
	Name             string `json:"name"`
	ParticipantAdded *bool  `json:"participant_added,omitempty"`
}

type JoinGroupRequest struct {
	Link string `json:"link"`
}

type JoinGroupResponse struct {
	Jid string `json:"jid"`
}

type PreviewGroupInviteRequest struct {
	Link string `json:"link"`
}

type GroupDetails struct {
	Description         *string `json:"description,omitempty"`
	DisappearingSeconds *int64  `json:"disappearing_seconds,omitempty"`
	Jid                 string  `json:"jid"`
	Name                string  `json:"name"`
	OnlyAdminsCanSend   bool    `json:"only_admins_can_send"`
	ParticipantCount    *int64  `json:"participant_count,omitempty"`
}

type SetGroupDescriptionRequest struct {
	Description string `json:"description"`
}

type GroupInvite struct {
	Link string `json:"link"`
}

type SetGroupNameRequest struct {
	Name string `json:"name"`
}

type GroupParticipant struct {
	IsAdmin      bool   `json:"is_admin"`
	IsSuperAdmin bool   `json:"is_super_admin"`
	Jid          string `json:"jid"`
}

type GroupParticipantRequest struct {
	Jid string `json:"jid"`
}

type GroupParticipantAddResult struct {
	Status string `json:"status"`
}

type GroupAdminRequest struct {
	IsAdmin bool `json:"is_admin"`
}

type GetGroupPermissionsResponse struct {
	JoinApprovalRequired bool  `json:"join_approval_required"`
	OnlyAdminsCanAdd     *bool `json:"only_admins_can_add,omitempty"`
	OnlyAdminsCanEdit    bool  `json:"only_admins_can_edit"`
	OnlyAdminsCanSend    bool  `json:"only_admins_can_send"`
}

type SetGroupPermissionRequest struct {
	Enabled    bool   `json:"enabled"`
	Permission string `json:"permission"`
}

type ListGroupJoinRequestsResponse struct {
	Jid         string    `json:"jid"`
	RequestedAt time.Time `json:"requested_at"`
}

type DecideGroupJoinRequestRequest struct {
	Action string `json:"action"`
}

type ListBusinessLabelsResponse struct {
	Color    int64  `json:"color"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision string `json:"revision"`
}

type RenameBusinessLabelRequest struct {
	Name     string `json:"name"`
	Revision string `json:"revision"`
}

type SetChatBusinessLabelRequest struct {
	Labeled  bool   `json:"labeled"`
	Revision string `json:"revision"`
}

type SetMessageBusinessLabelRequest struct {
	Labeled  bool   `json:"labeled"`
	Revision string `json:"revision"`
}

type SendAlbumParams struct {
	To string
}

type MessageResult struct {
	HDParentID *string   `json:"hd_parent_id,omitempty"`
	ID         string    `json:"id"`
	Session    string    `json:"session"`
	Status     string    `json:"status"`
	Timestamp  time.Time `json:"timestamp"`
	To         string    `json:"to"`
}

type AlbumResult struct {
	AlbumID string          `json:"album_id"`
	Items   []MessageResult `json:"items"`
	Status  string          `json:"status"`
}

type ContactInput struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

type SendContactRequest struct {
	Contacts []ContactInput `json:"contacts,omitempty"`
	Name     string         `json:"name,omitempty"`
	Phone    string         `json:"phone,omitempty"`
	To       string         `json:"to"`
}

type EditTextRequest struct {
	Chat string `json:"chat"`
	ID   string `json:"id"`
	Text string `json:"text"`
}

type SendLocationRequest struct {
	Address   *string `json:"address,omitempty"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      *string `json:"name,omitempty"`
	To        string  `json:"to"`
}

type SendMediaParams struct {
	To              string
	Kind            string
	ViewOnce        bool
	HD              bool
	Caption         string
	FileName        string
	Voice           bool
	GIF             bool
	VideoNote       bool
	DurationSeconds int64
	PackName        string
}

type SendConditionalMediaParams struct {
	To              string
	Kind            string
	ViewOnce        bool
	HD              bool
	Caption         string
	FileName        string
	Voice           bool
	GIF             bool
	VideoNote       bool
	DurationSeconds int64
	PackName        string
}

type SendPollRequest struct {
	MaxSelections *int64   `json:"max_selections,omitempty"`
	Options       []string `json:"options"`
	Question      string   `json:"question"`
	To            string   `json:"to"`
}

type SendPollVoteRequest struct {
	Creator *string  `json:"creator,omitempty"`
	Options []string `json:"options"`
	PollID  string   `json:"poll_id"`
	To      string   `json:"to"`
}

type SendReactionRequest struct {
	Chat   string  `json:"chat"`
	Emoji  string  `json:"emoji"`
	ID     string  `json:"id"`
	Sender *string `json:"sender,omitempty"`
}

type MarkReadRequest struct {
	Chat   string  `json:"chat"`
	ID     string  `json:"id"`
	Sender *string `json:"sender,omitempty"`
}

type RevokeMessageRequest struct {
	Chat string `json:"chat"`
	ID   string `json:"id"`
}

type SendHelloWorldRequest struct {
	To string `json:"to"`
}

type SendHelloWorldResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type SendTemplateRequest struct {
	Language   string    `json:"language"`
	Name       string    `json:"name"`
	Parameters *[]string `json:"parameters,omitempty"`
	To         string    `json:"to"`
}

type SendTemplateResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type TextMessageContextForward struct {
	Count *int64 `json:"count,omitempty"`
}

type TextMessageContextLink struct {
	Description *string `json:"description,omitempty"`
	Title       *string `json:"title,omitempty"`
	Url         string  `json:"url"`
}

type TextMessageContextReplyTo struct {
	ID     string  `json:"id"`
	Sender *string `json:"sender,omitempty"`
	Text   string  `json:"text"`
}

type TextMessageContext struct {
	Forward    *TextMessageContextForward `json:"forward,omitempty"`
	Link       *TextMessageContextLink    `json:"link,omitempty"`
	MentionAll *bool                      `json:"mention_all,omitempty"`
	Mentions   *[]string                  `json:"mentions,omitempty"`
	ReplyTo    *TextMessageContextReplyTo `json:"reply_to,omitempty"`
}

type SendTextRequest struct {
	Context *TextMessageContext `json:"context,omitempty"`
	Text    string              `json:"text"`
	To      string              `json:"to"`
}

type SendConditionalTextRequest struct {
	Context *TextMessageContext `json:"context,omitempty"`
	Text    string              `json:"text"`
	To      string              `json:"to"`
}

type SendVerifiedTextRequest struct {
	Owner string `json:"owner"`
	Text  string `json:"text"`
	To    string `json:"to"`
}

type CheckNumberRequest struct {
	Phone string `json:"phone"`
}

type CheckNumberResponse struct {
	Registered bool `json:"registered"`
}

type SendChatPresenceRequest struct {
	Chat  string `json:"chat"`
	State string `json:"state"`
}

type GetPrivacySettingsResponse struct {
	CallAdd      *string `json:"call_add,omitempty"`
	Defense      *string `json:"defense,omitempty"`
	GroupAdd     *string `json:"group_add,omitempty"`
	LastSeen     *string `json:"last_seen,omitempty"`
	Messages     *string `json:"messages,omitempty"`
	Online       *string `json:"online,omitempty"`
	Profile      *string `json:"profile,omitempty"`
	ReadReceipts *string `json:"read_receipts,omitempty"`
	Status       *string `json:"status,omitempty"`
	Stickers     *string `json:"stickers,omitempty"`
}

type SetPrivacySettingRequest struct {
	Setting string `json:"setting"`
	Value   string `json:"value"`
}

type SetPrivacySettingResponse struct {
	Setting string `json:"setting"`
	Value   string `json:"value"`
}

type GetOwnProfileResponse struct {
	About        *string `json:"about,omitempty"`
	Jid          string  `json:"jid"`
	PictureID    *string `json:"picture_id,omitempty"`
	PushName     *string `json:"push_name,omitempty"`
	VerifiedName *string `json:"verified_name,omitempty"`
}

type SetOwnProfileAboutRequest struct {
	DurationSeconds int64  `json:"duration_seconds"`
	Text            string `json:"text"`
}

type GetOwnAvatarResponse struct {
	ID  string `json:"id"`
	Url string `json:"url"`
}

type SetOwnProfileNameRequest struct {
	Name string `json:"name"`
}

type GetContactQRResponse struct {
	Link string `json:"link"`
}

type RevokeContactQRResponse struct {
	Link string `json:"link"`
}

type GetSessionQRResponse struct {
	Code    string `json:"code"`
	Session string `json:"session"`
}

type StatusUpdate struct {
	ExpiresAt time.Time `json:"expires_at"`
	From      string    `json:"from"`
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Text      *string   `json:"text,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type StatusAudience struct {
	ListedCount int64  `json:"listed_count"`
	Mode        string `json:"mode"`
}

type ReactToStatusRequest struct {
	Emoji string `json:"emoji"`
	From  string `json:"from"`
}

type ReplyToStatusRequest struct {
	From string `json:"from"`
	Text string `json:"text"`
}

type ViewStatusRequest struct {
	From string `json:"from"`
}

// GetHealth Verificar se o servidor está ativo.
func (c *Client) GetHealth(ctx context.Context) (GetHealthResponse, error) {
	return readJSON[GetHealthResponse](c.request(ctx, "GET", "/health", 200, requestOptions{}))
}

// GetMetrics Consultar as métricas da fila de webhooks.
func (c *Client) GetMetrics(ctx context.Context) (string, error) {
	return readText(c.request(ctx, "GET", "/metrics", 200, requestOptions{}))
}

// ListSessions Listar sessões.
func (c *Client) ListSessions(ctx context.Context) ([]Session, error) {
	return readJSON[[]Session](c.request(ctx, "GET", "/sessions", 200, requestOptions{}))
}

// CreateSession Criar uma sessão em STOPPED.
func (c *Client) CreateSession(ctx context.Context, body CreateSessionRequest) (Session, error) {
	return writeJSON[Session](ctx, c, "POST", "/sessions", 201, body)
}

// GetSession Consultar a sessão e atualizar seu estado real.
func (c *Client) GetSession(ctx context.Context, name string) (Session, error) {
	return readJSON[Session](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s", url.PathEscape(name)), 200, requestOptions{}))
}

// DeleteSession Excluir uma sessão parada e seus dados locais.
func (c *Client) DeleteSession(ctx context.Context, name string) error {
	return closeResponse(c.request(ctx, "DELETE", fmt.Sprintf("/sessions/%s", url.PathEscape(name)), 204, requestOptions{}))
}

// RejectCall Recusar uma chamada individual recebida.
func (c *Client) RejectCall(ctx context.Context, name string, body RejectCallRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/calls/reject", url.PathEscape(name)), 204, body))
}

// ListChannels Listar canais seguidos pela sessão.
func (c *Client) ListChannels(ctx context.Context, name string) ([]Channel, error) {
	return readJSON[[]Channel](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/channels", url.PathEscape(name)), 200, requestOptions{}))
}

// CreateChannel Criar um canal sem aceitar termos automaticamente.
func (c *Client) CreateChannel(ctx context.Context, name string, body CreateChannelRequest) (Channel, error) {
	return writeJSON[Channel](ctx, c, "POST", fmt.Sprintf("/sessions/%s/channels", url.PathEscape(name)), 201, body)
}

// PreviewChannel Consultar um canal pelo código ou link de convite.
func (c *Client) PreviewChannel(ctx context.Context, name string, body PreviewChannelRequest) (Channel, error) {
	return writeJSON[Channel](ctx, c, "POST", fmt.Sprintf("/sessions/%s/channels/preview", url.PathEscape(name)), 200, body)
}

// GetChannel Consultar o canal e o papel da sessão.
func (c *Client) GetChannel(ctx context.Context, name string, channel string) (Channel, error) {
	return readJSON[Channel](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/channels/%s", url.PathEscape(name), url.PathEscape(channel)), 200, requestOptions{}))
}

// FollowChannel Seguir um canal.
func (c *Client) FollowChannel(ctx context.Context, name string, channel string) error {
	return closeResponse(c.request(ctx, "PUT", fmt.Sprintf("/sessions/%s/channels/%s/follow", url.PathEscape(name), url.PathEscape(channel)), 204, requestOptions{}))
}

// UnfollowChannel Deixar de seguir um canal como assinante.
func (c *Client) UnfollowChannel(ctx context.Context, name string, channel string) error {
	return closeResponse(c.request(ctx, "DELETE", fmt.Sprintf("/sessions/%s/channels/%s/follow", url.PathEscape(name), url.PathEscape(channel)), 204, requestOptions{}))
}

// ListChannelMessages Consultar as publicações pelo identificador do servidor.
func (c *Client) ListChannelMessages(ctx context.Context, name string, channel string, params ListChannelMessagesParams) ([]ChannelMessage, error) {
	query := url.Values{}
	if params.Limit != 0 {
		query.Set("limit", fmt.Sprint(params.Limit))
	}
	if params.Before != 0 {
		query.Set("before", fmt.Sprint(params.Before))
	}
	return readJSON[[]ChannelMessage](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/channels/%s/messages", url.PathEscape(name), url.PathEscape(channel)), 200, requestOptions{query: query}))
}

// PostChannelText Publicar texto para os seguidores do canal.
func (c *Client) PostChannelText(ctx context.Context, name string, channel string, body PostChannelTextRequest) (ChannelPost, error) {
	return writeJSON[ChannelPost](ctx, c, "POST", fmt.Sprintf("/sessions/%s/channels/%s/messages", url.PathEscape(name), url.PathEscape(channel)), 200, body)
}

// EditChannelText Editar um texto pelo ID da publicação.
func (c *Client) EditChannelText(ctx context.Context, name string, channel string, id string, body EditChannelTextRequest) (ChannelPost, error) {
	return writeJSON[ChannelPost](ctx, c, "PATCH", fmt.Sprintf("/sessions/%s/channels/%s/messages/%s", url.PathEscape(name), url.PathEscape(channel), url.PathEscape(id)), 200, body)
}

// RevokeChannelMessage Revogar uma publicação do canal.
func (c *Client) RevokeChannelMessage(ctx context.Context, name string, channel string, id string) (ChannelPost, error) {
	return readJSON[ChannelPost](c.request(ctx, "DELETE", fmt.Sprintf("/sessions/%s/channels/%s/messages/%s", url.PathEscape(name), url.PathEscape(channel), url.PathEscape(id)), 200, requestOptions{}))
}

// ReactToChannelMessage Reagir à publicação ou remover a reação com uma string vazia.
func (c *Client) ReactToChannelMessage(ctx context.Context, name string, channel string, serverId string, body ReactToChannelMessageRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/channels/%s/messages/%s/reaction", url.PathEscape(name), url.PathEscape(channel), url.PathEscape(serverId)), 204, body))
}

// ViewChannelMessage Registrar uma visualização no canal.
func (c *Client) ViewChannelMessage(ctx context.Context, name string, channel string, serverId string) error {
	return closeResponse(c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/channels/%s/messages/%s/view", url.PathEscape(name), url.PathEscape(channel), url.PathEscape(serverId)), 204, requestOptions{}))
}

// SetChannelMute Silenciar ou reativar notificações do canal.
func (c *Client) SetChannelMute(ctx context.Context, name string, channel string, body SetChannelMuteRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/channels/%s/mute", url.PathEscape(name), url.PathEscape(channel)), 204, body))
}

// ListChannelUpdates Consultar as atualizações de contadores do canal.
func (c *Client) ListChannelUpdates(ctx context.Context, name string, channel string, params ListChannelUpdatesParams) ([]ChannelMessage, error) {
	query := url.Values{}
	if params.Limit != 0 {
		query.Set("limit", fmt.Sprint(params.Limit))
	}
	if params.After != 0 {
		query.Set("after", fmt.Sprint(params.After))
	}
	return readJSON[[]ChannelMessage](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/channels/%s/updates", url.PathEscape(name), url.PathEscape(channel)), 200, requestOptions{query: query}))
}

// ListChats Listar as conversas observadas pela sessão.
func (c *Client) ListChats(ctx context.Context, name string) ([]Chat, error) {
	return readJSON[[]Chat](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/chats", url.PathEscape(name)), 200, requestOptions{}))
}

// SetChatArchived Arquivar ou desarquivar uma conversa individual ou de grupo.
func (c *Client) SetChatArchived(ctx context.Context, name string, body SetChatArchivedRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/chats/archive", url.PathEscape(name)), 204, body))
}

// SetDisappearingTimer Configurar mensagens temporárias no privado ou em grupo.
func (c *Client) SetDisappearingTimer(ctx context.Context, name string, body SetDisappearingTimerRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/chats/disappearing", url.PathEscape(name)), 204, body))
}

// ChangeChat Configurar conversa ou marcar mensagem recebida com estrela.
func (c *Client) ChangeChat(ctx context.Context, name string, body ChangeChatRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/chats/settings", url.PathEscape(name)), 204, body))
}

// RequestHistory Pedir até 50 mensagens anteriores ao aparelho principal.
func (c *Client) RequestHistory(ctx context.Context, name string, jid string) (RequestHistoryResponse, error) {
	return readJSON[RequestHistoryResponse](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/chats/%s/history/request", url.PathEscape(name), url.PathEscape(jid)), 202, requestOptions{}))
}

// ListTextHistory Consultar o histórico local de uma conversa.
func (c *Client) ListTextHistory(ctx context.Context, name string, jid string, params ListTextHistoryParams) (TextHistoryPage, error) {
	query := url.Values{}
	if params.Download {
		query.Set("download", fmt.Sprint(params.Download))
	}
	if params.LocalPinned {
		query.Set("local_pinned", fmt.Sprint(params.LocalPinned))
	}
	if params.Search != "" {
		query.Set("search", params.Search)
	}
	if params.Cursor != "" {
		query.Set("cursor", params.Cursor)
	}
	if params.From != "" {
		query.Set("from", params.From)
	}
	if params.To != "" {
		query.Set("to", params.To)
	}
	return readJSON[TextHistoryPage](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/chats/%s/messages", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{query: query}))
}

// GetPollTally Consultar a apuração local da enquete.
func (c *Client) GetPollTally(ctx context.Context, name string, jid string, id string) (PollTally, error) {
	return readJSON[PollTally](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/chats/%s/polls/%s", url.PathEscape(name), url.PathEscape(jid), url.PathEscape(id)), 200, requestOptions{}))
}

// ClosePollTally Encerrar ou programar o encerramento da apuração local.
func (c *Client) ClosePollTally(ctx context.Context, name string, jid string, id string, body ClosePollTallyRequest) (PollTally, error) {
	return writeJSON[PollTally](ctx, c, "POST", fmt.Sprintf("/sessions/%s/chats/%s/polls/%s/close-tally", url.PathEscape(name), url.PathEscape(jid), url.PathEscape(id)), 200, body)
}

// ListCommunities Listar as comunidades da sessão.
func (c *Client) ListCommunities(ctx context.Context, name string) ([]Group, error) {
	return readJSON[[]Group](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/communities", url.PathEscape(name)), 200, requestOptions{}))
}

// CreateCommunity Criar uma comunidade sem incluir contatos.
func (c *Client) CreateCommunity(ctx context.Context, name string, body CreateCommunityRequest) (Group, error) {
	return writeJSON[Group](ctx, c, "POST", fmt.Sprintf("/sessions/%s/communities", url.PathEscape(name)), 201, body)
}

// GetCommunity Consultar comunidade, subgrupos e grupo de anúncios.
func (c *Client) GetCommunity(ctx context.Context, name string, community string) (Community, error) {
	return readJSON[Community](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/communities/%s", url.PathEscape(name), url.PathEscape(community)), 200, requestOptions{}))
}

// CreateCommunityGroup Criar um subgrupo na comunidade.
func (c *Client) CreateCommunityGroup(ctx context.Context, name string, community string, body CreateCommunityGroupRequest) (Group, error) {
	return writeJSON[Group](ctx, c, "POST", fmt.Sprintf("/sessions/%s/communities/%s/groups", url.PathEscape(name), url.PathEscape(community)), 201, body)
}

// LinkCommunityGroup Vincular um grupo existente à comunidade.
func (c *Client) LinkCommunityGroup(ctx context.Context, name string, community string, child string) error {
	return closeResponse(c.request(ctx, "PUT", fmt.Sprintf("/sessions/%s/communities/%s/groups/%s", url.PathEscape(name), url.PathEscape(community), url.PathEscape(child)), 204, requestOptions{}))
}

// UnlinkCommunityGroup Desvincular um subgrupo comum sem excluí-lo.
func (c *Client) UnlinkCommunityGroup(ctx context.Context, name string, community string, child string) error {
	return closeResponse(c.request(ctx, "DELETE", fmt.Sprintf("/sessions/%s/communities/%s/groups/%s", url.PathEscape(name), url.PathEscape(community), url.PathEscape(child)), 204, requestOptions{}))
}

// ListContacts Listar os contatos conhecidos pela sessão.
func (c *Client) ListContacts(ctx context.Context, name string) ([]Contact, error) {
	return readJSON[[]Contact](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/contacts", url.PathEscape(name)), 200, requestOptions{}))
}

// ResolveBusinessLink Consultar um link comercial sem enviar o rascunho.
func (c *Client) ResolveBusinessLink(ctx context.Context, name string, body ResolveBusinessLinkRequest) (BusinessLink, error) {
	return writeJSON[BusinessLink](ctx, c, "POST", fmt.Sprintf("/sessions/%s/contacts/business/resolve", url.PathEscape(name)), 200, body)
}

// ResolveContactQR Resolver o link de um QR de contato.
func (c *Client) ResolveContactQR(ctx context.Context, name string, body ResolveContactQRRequest) (Contact, error) {
	return writeJSON[Contact](ctx, c, "POST", fmt.Sprintf("/sessions/%s/contacts/qr/resolve", url.PathEscape(name)), 200, body)
}

// SearchContacts Buscar por nome ou JID nos contatos da sessão.
func (c *Client) SearchContacts(ctx context.Context, name string, body SearchContactsRequest) ([]Contact, error) {
	return writeJSON[[]Contact](ctx, c, "POST", fmt.Sprintf("/sessions/%s/contacts/search", url.PathEscape(name)), 200, body)
}

// GetContact Consultar nomes e equivalência entre LID e telefone.
func (c *Client) GetContact(ctx context.Context, name string, jid string) (GetContactResponse, error) {
	return readJSON[GetContactResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/contacts/%s", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// GetContactAvatar Obter endereço da foto de um contato.
func (c *Client) GetContactAvatar(ctx context.Context, name string, jid string) (GetContactAvatarResponse, error) {
	return readJSON[GetContactAvatarResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/contacts/%s/avatar", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// IsContactBlocked Consultar se a sessão bloqueou um contato individual.
func (c *Client) IsContactBlocked(ctx context.Context, name string, jid string) (IsContactBlockedResponse, error) {
	return readJSON[IsContactBlockedResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/contacts/%s/blocked", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// GetContactBusinessProfile Consultar o perfil comercial de um contato.
func (c *Client) GetContactBusinessProfile(ctx context.Context, name string, jid string) (BusinessProfile, error) {
	return readJSON[BusinessProfile](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/contacts/%s/business", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// GetContactProfile Consultar perfil público de um contato.
func (c *Client) GetContactProfile(ctx context.Context, name string, jid string) (GetContactProfileResponse, error) {
	return readJSON[GetContactProfileResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/contacts/%s/profile", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// ListGroups Listar os grupos da sessão.
func (c *Client) ListGroups(ctx context.Context, name string) ([]Group, error) {
	return readJSON[[]Group](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups", url.PathEscape(name)), 200, requestOptions{}))
}

// CreateGroup Criar um grupo com um participante inicial.
func (c *Client) CreateGroup(ctx context.Context, name string, body CreateGroupRequest) (CreatedGroup, error) {
	return writeJSON[CreatedGroup](ctx, c, "POST", fmt.Sprintf("/sessions/%s/groups", url.PathEscape(name)), 201, body)
}

// JoinGroup Solicitar entrada no grupo por convite.
func (c *Client) JoinGroup(ctx context.Context, name string, body JoinGroupRequest) (JoinGroupResponse, error) {
	return writeJSON[JoinGroupResponse](ctx, c, "POST", fmt.Sprintf("/sessions/%s/groups/invites/join", url.PathEscape(name)), 200, body)
}

// PreviewGroupInvite Consultar o grupo de um convite sem entrar.
func (c *Client) PreviewGroupInvite(ctx context.Context, name string, body PreviewGroupInviteRequest) (Group, error) {
	return writeJSON[Group](ctx, c, "POST", fmt.Sprintf("/sessions/%s/groups/invites/preview", url.PathEscape(name)), 200, body)
}

// GetGroup Consultar detalhes de um grupo.
func (c *Client) GetGroup(ctx context.Context, name string, jid string) (GroupDetails, error) {
	return readJSON[GroupDetails](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups/%s", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// SetGroupDescription Alterar ou limpar a descrição do grupo.
func (c *Client) SetGroupDescription(ctx context.Context, name string, jid string, body SetGroupDescriptionRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/groups/%s/description", url.PathEscape(name), url.PathEscape(jid)), 204, body))
}

// GetGroupInviteLink Consultar o link atual de convite do grupo.
func (c *Client) GetGroupInviteLink(ctx context.Context, name string, jid string) (GroupInvite, error) {
	return readJSON[GroupInvite](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups/%s/invite", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// RevokeGroupInviteLink Revogar e substituir o link de convite do grupo.
func (c *Client) RevokeGroupInviteLink(ctx context.Context, name string, jid string) (GroupInvite, error) {
	return readJSON[GroupInvite](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/groups/%s/invite/revoke", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// LeaveGroup Sair do grupo.
func (c *Client) LeaveGroup(ctx context.Context, name string, jid string) error {
	return closeResponse(c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/groups/%s/leave", url.PathEscape(name), url.PathEscape(jid)), 204, requestOptions{}))
}

// SetGroupName Alterar o nome do grupo.
func (c *Client) SetGroupName(ctx context.Context, name string, jid string, body SetGroupNameRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/groups/%s/name", url.PathEscape(name), url.PathEscape(jid)), 204, body))
}

// ListGroupParticipants Listar participantes de um grupo.
func (c *Client) ListGroupParticipants(ctx context.Context, name string, jid string) ([]GroupParticipant, error) {
	return readJSON[[]GroupParticipant](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups/%s/participants", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// AddGroupParticipant Adicionar um participante ao grupo.
func (c *Client) AddGroupParticipant(ctx context.Context, name string, jid string, body GroupParticipantRequest) (GroupParticipantAddResult, error) {
	return writeJSON[GroupParticipantAddResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/groups/%s/participants", url.PathEscape(name), url.PathEscape(jid)), 200, body)
}

// SetGroupAdmin Promover ou rebaixar um administrador do grupo.
func (c *Client) SetGroupAdmin(ctx context.Context, name string, jid string, participant string, body GroupAdminRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/groups/%s/participants/%s", url.PathEscape(name), url.PathEscape(jid), url.PathEscape(participant)), 204, body))
}

// RemoveGroupParticipant Remover um participante do grupo.
func (c *Client) RemoveGroupParticipant(ctx context.Context, name string, jid string, participant string) error {
	return closeResponse(c.request(ctx, "DELETE", fmt.Sprintf("/sessions/%s/groups/%s/participants/%s", url.PathEscape(name), url.PathEscape(jid), url.PathEscape(participant)), 204, requestOptions{}))
}

// GetGroupPermissions Consultar permissões do grupo.
func (c *Client) GetGroupPermissions(ctx context.Context, name string, jid string) (GetGroupPermissionsResponse, error) {
	return readJSON[GetGroupPermissionsResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups/%s/permissions", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// SetGroupPermission Alterar uma permissão do grupo.
func (c *Client) SetGroupPermission(ctx context.Context, name string, jid string, body SetGroupPermissionRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/groups/%s/permissions", url.PathEscape(name), url.PathEscape(jid)), 204, body))
}

// SetGroupPhoto Definir uma foto JPEG para o grupo.
func (c *Client) SetGroupPhoto(ctx context.Context, name string, jid string, contentType string, body io.Reader) error {
	return closeResponse(c.request(ctx, "PUT", fmt.Sprintf("/sessions/%s/groups/%s/photo", url.PathEscape(name), url.PathEscape(jid)), 204, requestOptions{contentType: contentType, body: body}))
}

// RemoveGroupPhoto Remover a foto do grupo.
func (c *Client) RemoveGroupPhoto(ctx context.Context, name string, jid string) error {
	return closeResponse(c.request(ctx, "DELETE", fmt.Sprintf("/sessions/%s/groups/%s/photo", url.PathEscape(name), url.PathEscape(jid)), 204, requestOptions{}))
}

// ListGroupJoinRequests Listar solicitações de entrada.
func (c *Client) ListGroupJoinRequests(ctx context.Context, name string, jid string) ([]ListGroupJoinRequestsResponse, error) {
	return readJSON[[]ListGroupJoinRequestsResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups/%s/requests", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// DecideGroupJoinRequest Aprovar ou recusar uma solicitação de entrada.
func (c *Client) DecideGroupJoinRequest(ctx context.Context, name string, jid string, participant string, body DecideGroupJoinRequestRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/groups/%s/requests/%s", url.PathEscape(name), url.PathEscape(jid), url.PathEscape(participant)), 204, body))
}

// ListBusinessLabels Listar rótulos comerciais observados no vínculo atual.
func (c *Client) ListBusinessLabels(ctx context.Context, name string) ([]ListBusinessLabelsResponse, error) {
	return readJSON[[]ListBusinessLabelsResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/labels", url.PathEscape(name)), 200, requestOptions{}))
}

// RenameBusinessLabel Renomear um rótulo comercial observado, preservando a cor.
func (c *Client) RenameBusinessLabel(ctx context.Context, name string, label string, body RenameBusinessLabelRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/labels/%s", url.PathEscape(name), url.PathEscape(label)), 204, body))
}

// SetChatBusinessLabel Associar ou desassociar um rótulo comercial de uma conversa.
func (c *Client) SetChatBusinessLabel(ctx context.Context, name string, label string, jid string, body SetChatBusinessLabelRequest) error {
	return closeResponse(c.requestJSON(ctx, "PUT", fmt.Sprintf("/sessions/%s/labels/%s/chats/%s", url.PathEscape(name), url.PathEscape(label), url.PathEscape(jid)), 204, body))
}

// SetMessageBusinessLabel Associar ou desassociar um rótulo comercial de uma mensagem privada recebida.
func (c *Client) SetMessageBusinessLabel(ctx context.Context, name string, label string, jid string, id string, body SetMessageBusinessLabelRequest) error {
	return closeResponse(c.requestJSON(ctx, "PUT", fmt.Sprintf("/sessions/%s/labels/%s/chats/%s/messages/%s", url.PathEscape(name), url.PathEscape(label), url.PathEscape(jid), url.PathEscape(id)), 204, body))
}

// LogoutSession Desvincular o aparelho da sessão.
func (c *Client) LogoutSession(ctx context.Context, name string) (Session, error) {
	return readJSON[Session](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/logout", url.PathEscape(name)), 200, requestOptions{}))
}

// DownloadMedia Baixar um anexo recebido. Feche o corpo da resposta após a leitura.
func (c *Client) DownloadMedia(ctx context.Context, name string, id string) (*http.Response, error) {
	return c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/media/%s", url.PathEscape(name), url.PathEscape(id)), 200, requestOptions{})
}

// DeleteMedia Excluir um anexo recebido.
func (c *Client) DeleteMedia(ctx context.Context, name string, id string) error {
	return closeResponse(c.request(ctx, "DELETE", fmt.Sprintf("/sessions/%s/media/%s", url.PathEscape(name), url.PathEscape(id)), 204, requestOptions{}))
}

// SendAlbum Enviar um álbum de imagens e vídeos pela sessão vinculada.
func (c *Client) SendAlbum(ctx context.Context, name string, params SendAlbumParams, contentType string, body io.Reader) (AlbumResult, error) {
	query := url.Values{}
	query.Set("to", params.To)
	return readJSON[AlbumResult](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/messages/album", url.PathEscape(name)), 200, requestOptions{query: query, contentType: contentType, body: body}))
}

// SendContact Enviar um ou mais cartões de contato.
func (c *Client) SendContact(ctx context.Context, name string, body SendContactRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/contact", url.PathEscape(name)), 200, body)
}

// EditText Editar uma mensagem de texto própria no privado ou em grupo.
func (c *Client) EditText(ctx context.Context, name string, body EditTextRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/messages/edit", url.PathEscape(name)), 204, body))
}

// SendLocation Enviar uma localização fixa.
func (c *Client) SendLocation(ctx context.Context, name string, body SendLocationRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/location", url.PathEscape(name)), 200, body)
}

// SendMedia Enviar um arquivo em uma sessão WORKING ou Cloud.
func (c *Client) SendMedia(ctx context.Context, name string, params SendMediaParams, contentType string, body io.Reader) (MessageResult, error) {
	query := url.Values{}
	query.Set("to", params.To)
	query.Set("kind", params.Kind)
	if params.ViewOnce {
		query.Set("view_once", fmt.Sprint(params.ViewOnce))
	}
	if params.HD {
		query.Set("hd", fmt.Sprint(params.HD))
	}
	if params.Caption != "" {
		query.Set("caption", params.Caption)
	}
	if params.FileName != "" {
		query.Set("file_name", params.FileName)
	}
	if params.Voice {
		query.Set("voice", fmt.Sprint(params.Voice))
	}
	if params.GIF {
		query.Set("gif", fmt.Sprint(params.GIF))
	}
	if params.VideoNote {
		query.Set("video_note", fmt.Sprint(params.VideoNote))
	}
	if params.DurationSeconds != 0 {
		query.Set("duration_seconds", fmt.Sprint(params.DurationSeconds))
	}
	if params.PackName != "" {
		query.Set("pack_name", params.PackName)
	}
	return readJSON[MessageResult](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/messages/media", url.PathEscape(name)), 200, requestOptions{query: query, contentType: contentType, body: body}))
}

// SendConditionalMedia Enviar mídia pela versão exibida da sessão QR.
func (c *Client) SendConditionalMedia(ctx context.Context, name string, ifMatch string, params SendConditionalMediaParams, contentType string, body io.Reader) (MessageResult, error) {
	query := url.Values{}
	query.Set("to", params.To)
	query.Set("kind", params.Kind)
	if params.ViewOnce {
		query.Set("view_once", fmt.Sprint(params.ViewOnce))
	}
	if params.HD {
		query.Set("hd", fmt.Sprint(params.HD))
	}
	if params.Caption != "" {
		query.Set("caption", params.Caption)
	}
	if params.FileName != "" {
		query.Set("file_name", params.FileName)
	}
	if params.Voice {
		query.Set("voice", fmt.Sprint(params.Voice))
	}
	if params.GIF {
		query.Set("gif", fmt.Sprint(params.GIF))
	}
	if params.VideoNote {
		query.Set("video_note", fmt.Sprint(params.VideoNote))
	}
	if params.DurationSeconds != 0 {
		query.Set("duration_seconds", fmt.Sprint(params.DurationSeconds))
	}
	if params.PackName != "" {
		query.Set("pack_name", params.PackName)
	}
	return readJSON[MessageResult](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/messages/media/conditional", url.PathEscape(name)), 200, requestOptions{ifMatch: ifMatch, query: query, contentType: contentType, body: body}))
}

// SendPoll Criar uma enquete de texto.
func (c *Client) SendPoll(ctx context.Context, name string, body SendPollRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/poll", url.PathEscape(name)), 200, body)
}

// SendPollVote Registrar um voto em uma enquete.
func (c *Client) SendPollVote(ctx context.Context, name string, body SendPollVoteRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/poll/vote", url.PathEscape(name)), 200, body)
}

// SendReaction Reagir a uma mensagem recebida no privado ou em grupo.
func (c *Client) SendReaction(ctx context.Context, name string, body SendReactionRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/messages/reaction", url.PathEscape(name)), 204, body))
}

// MarkRead Enviar recibo de leitura de uma mensagem individual ou de grupo.
func (c *Client) MarkRead(ctx context.Context, name string, body MarkReadRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/messages/read", url.PathEscape(name)), 204, body))
}

// RevokeMessage Apagar para todos uma mensagem própria no privado ou em grupo.
func (c *Client) RevokeMessage(ctx context.Context, name string, body RevokeMessageRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/messages/revoke", url.PathEscape(name)), 204, body))
}

// SendHelloWorld Enviar o template de teste hello_world pela sessão Cloud.
func (c *Client) SendHelloWorld(ctx context.Context, name string, body SendHelloWorldRequest) (SendHelloWorldResponse, error) {
	return writeJSON[SendHelloWorldResponse](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/template", url.PathEscape(name)), 200, body)
}

// SendTemplate Enviar template aprovado pela sessão Cloud.
func (c *Client) SendTemplate(ctx context.Context, name string, body SendTemplateRequest) (SendTemplateResponse, error) {
	return writeJSON[SendTemplateResponse](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/template/custom", url.PathEscape(name)), 200, body)
}

// SendText Enviar texto por uma sessão WORKING ou pela sessão Cloud configurada.
func (c *Client) SendText(ctx context.Context, name string, body SendTextRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/text", url.PathEscape(name)), 200, body)
}

// SendConditionalText Enviar texto pela versão exibida da sessão QR.
func (c *Client) SendConditionalText(ctx context.Context, name string, ifMatch string, body SendConditionalTextRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/text/conditional", url.PathEscape(name)), 200, body, ifMatch)
}

// SendVerifiedText Responder somente pelo aparelho vinculado à mensagem original.
func (c *Client) SendVerifiedText(ctx context.Context, name string, body SendVerifiedTextRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/text/verified", url.PathEscape(name)), 200, body)
}

// CheckNumber Verificar se um número está cadastrado no WhatsApp.
func (c *Client) CheckNumber(ctx context.Context, name string, body CheckNumberRequest) (CheckNumberResponse, error) {
	return writeJSON[CheckNumberResponse](ctx, c, "POST", fmt.Sprintf("/sessions/%s/numbers/check", url.PathEscape(name)), 200, body)
}

// SendChatPresence Exibir ou limpar o indicador de digitação ou gravação em uma conversa individual ou de grupo.
func (c *Client) SendChatPresence(ctx context.Context, name string, body SendChatPresenceRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/presence", url.PathEscape(name)), 204, body))
}

// GetPrivacySettings Consultar as configurações de privacidade do perfil.
func (c *Client) GetPrivacySettings(ctx context.Context, name string) (GetPrivacySettingsResponse, error) {
	return readJSON[GetPrivacySettingsResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/privacy", url.PathEscape(name)), 200, requestOptions{}))
}

// SetPrivacySetting Alterar uma opção de privacidade do vínculo e confirmar por releitura.
func (c *Client) SetPrivacySetting(ctx context.Context, name string, ifMatch string, body SetPrivacySettingRequest) (SetPrivacySettingResponse, error) {
	return writeJSON[SetPrivacySettingResponse](ctx, c, "PATCH", fmt.Sprintf("/sessions/%s/privacy", url.PathEscape(name)), 200, body, ifMatch)
}

// GetOwnProfile Consultar o perfil da sessão.
func (c *Client) GetOwnProfile(ctx context.Context, name string) (GetOwnProfileResponse, error) {
	return readJSON[GetOwnProfileResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/profile", url.PathEscape(name)), 200, requestOptions{}))
}

// SetOwnProfileAbout Alterar o recado do próprio perfil.
func (c *Client) SetOwnProfileAbout(ctx context.Context, name string, body SetOwnProfileAboutRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/profile/about", url.PathEscape(name)), 204, body))
}

// GetOwnAvatar Obter endereço da foto da sessão.
func (c *Client) GetOwnAvatar(ctx context.Context, name string) (GetOwnAvatarResponse, error) {
	return readJSON[GetOwnAvatarResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/profile/avatar", url.PathEscape(name)), 200, requestOptions{}))
}

// GetBusinessProfile Consultar o perfil comercial da própria sessão.
func (c *Client) GetBusinessProfile(ctx context.Context, name string) (BusinessProfile, error) {
	return readJSON[BusinessProfile](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/profile/business", url.PathEscape(name)), 200, requestOptions{}))
}

// SetOwnProfileName Alterar o nome do perfil próprio.
func (c *Client) SetOwnProfileName(ctx context.Context, name string, body SetOwnProfileNameRequest) error {
	return closeResponse(c.requestJSON(ctx, "PATCH", fmt.Sprintf("/sessions/%s/profile/name", url.PathEscape(name)), 204, body))
}

// GetContactQR Obter o link do QR de contato da sessão.
func (c *Client) GetContactQR(ctx context.Context, name string) (GetContactQRResponse, error) {
	return readJSON[GetContactQRResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/profile/qr", url.PathEscape(name)), 200, requestOptions{}))
}

// RevokeContactQR Revogar o QR de contato e obter o novo link.
func (c *Client) RevokeContactQR(ctx context.Context, name string, ifMatch string) (RevokeContactQRResponse, error) {
	return readJSON[RevokeContactQRResponse](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/profile/qr/revoke", url.PathEscape(name)), 200, requestOptions{ifMatch: ifMatch}))
}

// GetSessionQR Consultar o QR textual do pareamento.
func (c *Client) GetSessionQR(ctx context.Context, name string) (GetSessionQRResponse, error) {
	return readJSON[GetSessionQRResponse](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/qr", url.PathEscape(name)), 200, requestOptions{}))
}

// StartSession Iniciar a sessão.
func (c *Client) StartSession(ctx context.Context, name string) (Session, error) {
	return readJSON[Session](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/start", url.PathEscape(name)), 200, requestOptions{}))
}

// ListStatuses Listar atualizações de Status recebidas.
func (c *Client) ListStatuses(ctx context.Context, name string) ([]StatusUpdate, error) {
	return readJSON[[]StatusUpdate](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/statuses", url.PathEscape(name)), 200, requestOptions{}))
}

// GetStatusAudience Consultar a configuração de audiência do Status.
func (c *Client) GetStatusAudience(ctx context.Context, name string) (StatusAudience, error) {
	return readJSON[StatusAudience](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/statuses/audience", url.PathEscape(name)), 200, requestOptions{}))
}

// ReactToStatus Reagir em privado a um Status.
func (c *Client) ReactToStatus(ctx context.Context, name string, id string, body ReactToStatusRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/statuses/%s/reaction", url.PathEscape(name), url.PathEscape(id)), 204, body))
}

// ReplyToStatus Responder em privado ao autor de um Status.
func (c *Client) ReplyToStatus(ctx context.Context, name string, id string, body ReplyToStatusRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/statuses/%s/reply", url.PathEscape(name), url.PathEscape(id)), 204, body))
}

// ViewStatus Enviar recibo de visualização de Status.
func (c *Client) ViewStatus(ctx context.Context, name string, id string, body ViewStatusRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/statuses/%s/view", url.PathEscape(name), url.PathEscape(id)), 204, body))
}

// StopSession Parar a sessão.
func (c *Client) StopSession(ctx context.Context, name string) (Session, error) {
	return readJSON[Session](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/stop", url.PathEscape(name)), 200, requestOptions{}))
}
