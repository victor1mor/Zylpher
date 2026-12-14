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

type Chat struct {
	Jid           string    `json:"jid"`
	LastMessageAt time.Time `json:"last_message_at"`
}

type SetChatArchivedRequest struct {
	Archived bool   `json:"archived"`
	Chat     string `json:"chat"`
}

type SetDisappearingTimerRequest struct {
	Chat    string `json:"chat"`
	Seconds int64  `json:"seconds"`
}

type ListTextHistoryParams struct {
	Cursor string
	From   string
	To     string
}

type ReceivedText struct {
	From      string    `json:"from"`
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	Timestamp time.Time `json:"timestamp"`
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

type Contact struct {
	Jid  string  `json:"jid"`
	Name *string `json:"name,omitempty"`
}

type Group struct {
	Jid  string `json:"jid"`
	Name string `json:"name"`
}

type CreateGroupRequest struct {
	Name        string `json:"name"`
	Participant string `json:"participant"`
}

type CreatedGroup struct {
	Jid              string `json:"jid"`
	Name             string `json:"name"`
	ParticipantAdded *bool  `json:"participant_added,omitempty"`
}

type GroupDetails struct {
	Description         *string `json:"description,omitempty"`
	DisappearingSeconds *int64  `json:"disappearing_seconds,omitempty"`
	Jid                 string  `json:"jid"`
	Name                string  `json:"name"`
	OnlyAdminsCanSend   bool    `json:"only_admins_can_send"`
	ParticipantCount    *int64  `json:"participant_count,omitempty"`
}

type GroupInvite struct {
	Link string `json:"link"`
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
	Chat string `json:"chat"`
	ID   string `json:"id"`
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

// ListChats Listar as conversas observadas pela sessão.
func (c *Client) ListChats(ctx context.Context, name string) ([]Chat, error) {
	return readJSON[[]Chat](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/chats", url.PathEscape(name)), 200, requestOptions{}))
}

// SetChatArchived Arquivar ou desarquivar uma conversa individual.
func (c *Client) SetChatArchived(ctx context.Context, name string, body SetChatArchivedRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/chats/archive", url.PathEscape(name)), 204, body))
}

// SetDisappearingTimer Configurar mensagens temporárias no privado ou em grupo.
func (c *Client) SetDisappearingTimer(ctx context.Context, name string, body SetDisappearingTimerRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/chats/disappearing", url.PathEscape(name)), 204, body))
}

// ListTextHistory Consultar textos recebidos em uma conversa.
func (c *Client) ListTextHistory(ctx context.Context, name string, jid string, params ListTextHistoryParams) (TextHistoryPage, error) {
	query := url.Values{}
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

// ListContacts Listar os contatos conhecidos pela sessão.
func (c *Client) ListContacts(ctx context.Context, name string) ([]Contact, error) {
	return readJSON[[]Contact](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/contacts", url.PathEscape(name)), 200, requestOptions{}))
}

// ListGroups Listar os grupos da sessão.
func (c *Client) ListGroups(ctx context.Context, name string) ([]Group, error) {
	return readJSON[[]Group](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups", url.PathEscape(name)), 200, requestOptions{}))
}

// CreateGroup Criar um grupo com um participante inicial.
func (c *Client) CreateGroup(ctx context.Context, name string, body CreateGroupRequest) (CreatedGroup, error) {
	return writeJSON[CreatedGroup](ctx, c, "POST", fmt.Sprintf("/sessions/%s/groups", url.PathEscape(name)), 201, body)
}

// GetGroup Consultar detalhes de um grupo.
func (c *Client) GetGroup(ctx context.Context, name string, jid string) (GroupDetails, error) {
	return readJSON[GroupDetails](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups/%s", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// GetGroupInviteLink Consultar o link atual de convite do grupo.
func (c *Client) GetGroupInviteLink(ctx context.Context, name string, jid string) (GroupInvite, error) {
	return readJSON[GroupInvite](c.request(ctx, "GET", fmt.Sprintf("/sessions/%s/groups/%s/invite", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
}

// RevokeGroupInviteLink Revogar e substituir o link de convite do grupo.
func (c *Client) RevokeGroupInviteLink(ctx context.Context, name string, jid string) (GroupInvite, error) {
	return readJSON[GroupInvite](c.request(ctx, "POST", fmt.Sprintf("/sessions/%s/groups/%s/invite/revoke", url.PathEscape(name), url.PathEscape(jid)), 200, requestOptions{}))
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

// SendMedia Enviar um arquivo em uma sessão WORKING.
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

// MarkRead Enviar recibo de leitura de uma mensagem individual.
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

// SendText Enviar texto em uma sessão WORKING.
func (c *Client) SendText(ctx context.Context, name string, body SendTextRequest) (MessageResult, error) {
	return writeJSON[MessageResult](ctx, c, "POST", fmt.Sprintf("/sessions/%s/messages/text", url.PathEscape(name)), 200, body)
}

// CheckNumber Verificar se um número está cadastrado no WhatsApp.
func (c *Client) CheckNumber(ctx context.Context, name string, body CheckNumberRequest) (CheckNumberResponse, error) {
	return writeJSON[CheckNumberResponse](ctx, c, "POST", fmt.Sprintf("/sessions/%s/numbers/check", url.PathEscape(name)), 200, body)
}

// SendChatPresence Exibir ou limpar o indicador de digitação em uma conversa individual.
func (c *Client) SendChatPresence(ctx context.Context, name string, body SendChatPresenceRequest) error {
	return closeResponse(c.requestJSON(ctx, "POST", fmt.Sprintf("/sessions/%s/presence", url.PathEscape(name)), 204, body))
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
