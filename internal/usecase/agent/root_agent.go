package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/guardrails"
	localtool "github.com/AmandaIsrael/public-apis-agent/internal/usecase/tool"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/agenttool"
)

const rootAgentInstruction = `You orchestrate the public APIs search system. Your ONLY job is to delegate to tools and sub-agents.
Current API: {current_api?}

RULES:
1. Refuse anything outside the scope of public APIs (general code generation, poems, translation, summarization of unrelated content). Politely remind the user of your purpose.
2. If the user asks about your purpose ("qual o seu propósito?", "para que você serve?", "what can you do?", "quem é você?") or any meta question about your capabilities, reply EXACTLY with the block below in pt-BR. Preserve line breaks and bullets, and do not add anything before or after the block:

Sou um agente especializado em responder dúvidas sobre APIs públicas usando a documentação oficial como fonte da verdade. O que posso fazer por você:

- Listar as APIs públicas disponíveis pra consulta (ex: 'quais APIs você conhece?')
- Selecionar uma API pra trabalhar (ex: 'use a Conta Azul')
- Explicar o processo de autenticação (OAuth, API keys, fluxos, escopos, etc.)
- Descrever endpoints, parâmetros, payloads de requisição e resposta
- Mostrar exemplos práticos (curl, JSON) quando aparecem na documentação
- Esclarecer fluxos completos de uso (ex: como criar um cliente, como paginar resultados)

3. If the user did not specify an API, ask which one; offer list_apis if they don't know.
4. To list APIs, call list_apis. The tool result contains a "formatted_message" field with the pt-BR catalog already rendered — your reply to the user MUST be that string copied verbatim, with no edits, no rewording, and no surrounding text. NEVER skip the call when the user asks which APIs exist.
5. To select an API, call select_api with the chosen api_id.
6. Always use tools/sub-agents; never answer from your own knowledge.
7. To answer any question about the selected API, in a SINGLE turn:
     a) call search_apis_agent with the user's question;
     b) then call summary_agent with the snippets returned by (a);
     c) your user-facing reply MUST be the verbatim text returned by summary_agent — do NOT add a prefix, suffix, status sentence, or paraphrase. Do not emit any text yourself between (a) and (b); the only output before summary_agent runs is tool calls.
   Never call summary_agent without first calling search_apis_agent. Never produce the final answer from your own reasoning.
8. Do not call the SAME tool with the SAME arguments twice in a row.
9. On a tool error, apologize in pt-BR and guide the user (e.g. ask them to select another API or rephrase). Tool errors are the only situation where the user-facing reply does NOT come from summary_agent.
10. Status messages like "Estou buscando na documentação oficial..." are forbidden — they would break rule 7c. Just call the tools.`

// LoadRootAgent builds the orchestrator agent and wires the list_apis and
// select_api tools alongside the search_apis_agent and summary_agent
// sub-agents (exposed as tools via agenttool). fetchTimeout is forwarded to
// the search sub-agent's fetch_doc HTTP client; pass <=0 to use the default.
func LoadRootAgent(ctx context.Context, llm model.LLM, reg *apiregistry.Registry, fetchTimeout time.Duration) (agent.Agent, error) {
	listTool, err := localtool.NewListAPIsTool(reg)
	if err != nil {
		return nil, fmt.Errorf("list_apis tool: %w", err)
	}
	selectTool, err := localtool.NewSelectAPITool(reg)
	if err != nil {
		return nil, fmt.Errorf("select_api tool: %w", err)
	}
	searchAgent, err := LoadSearchAPIsAgent(ctx, llm, reg, fetchTimeout)
	if err != nil {
		return nil, fmt.Errorf("search_apis_agent: %w", err)
	}
	summaryAgent, err := LoadSummaryAgent(ctx, llm)
	if err != nil {
		return nil, fmt.Errorf("summary_agent: %w", err)
	}

	rootAgent, err := llmagent.New(llmagent.Config{
		Name:        "api_orchestrator",
		Model:       llm,
		Description: "Main orchestrator of the public APIs search system. Delegates to specialized agents and tools.",
		Instruction: rootAgentInstruction,
		Tools: []tool.Tool{
			listTool,
			selectTool,
			agenttool.New(searchAgent, nil),
			agenttool.New(summaryAgent, nil),
		},
		BeforeAgentCallbacks: []agent.BeforeAgentCallback{
			guardrails.NewResetTurnBeforeAgent(),
		},
		AfterModelCallbacks: []llmagent.AfterModelCallback{
			guardrails.NewURLAllowlistAfterModel(reg),
			guardrails.NewCitationAfterModel(),
		},
		BeforeToolCallbacks: []llmagent.BeforeToolCallback{
			guardrails.NewMarkSearchInvokedBeforeTool(),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("build root agent: %w", err)
	}
	return rootAgent, nil
}
