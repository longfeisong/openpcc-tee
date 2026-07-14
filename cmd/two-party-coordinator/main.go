package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/openpcc/openpcc/attestation/remote"
	rtrpb "github.com/openpcc/openpcc/gen/protos/router"
	"github.com/openpcc/openpcc/proton"
	"github.com/openpcc/openpcc/router/api"
	"github.com/openpcc/openpcc/tags"
	"github.com/openpcc/openpcc/twopc"
	"github.com/openpcc/openpcc/uuidv7"
	"google.golang.org/protobuf/proto"
)

type twoPCSessionRequest struct {
	SessionID string     `json:"session_id"`
	Modulus   int64      `json:"modulus"`
	Operation string     `json:"operation"`
	Weights   [][]uint64 `json:"weights,omitempty"`
}

type twoPCInputShareRequest struct {
	Share         int64      `json:"share"`
	VectorShare   []uint64   `json:"vector_share,omitempty"`
	MatrixShare   [][]uint64 `json:"matrix_share,omitempty"`
	XShare        []uint64   `json:"x_share,omitempty"`
	YShare        []uint64   `json:"y_share,omitempty"`
	TripleAShare  []uint64   `json:"triple_a_share,omitempty"`
	TripleBShare  []uint64   `json:"triple_b_share,omitempty"`
	TripleCShare  []uint64   `json:"triple_c_share,omitempty"`
	OpenedD       []uint64   `json:"opened_d,omitempty"`
	OpenedE       []uint64   `json:"opened_e,omitempty"`
	AddPublicTerm *bool      `json:"add_public_term,omitempty"`
}

type twoPCSessionResponse struct {
	SessionID         string     `json:"session_id"`
	Node              string     `json:"node"`
	Operation         string     `json:"operation"`
	Modulus           int64      `json:"modulus"`
	InputShare        *int64     `json:"input_share,omitempty"`
	OutputShare       *int64     `json:"output_share,omitempty"`
	InputVectorShare  []uint64   `json:"input_vector_share,omitempty"`
	OutputVectorShare []uint64   `json:"output_vector_share,omitempty"`
	InputMatrixShare  [][]uint64 `json:"input_matrix_share,omitempty"`
	OutputMatrixShare [][]uint64 `json:"output_matrix_share,omitempty"`
	MaskDShare        []uint64   `json:"mask_d_share,omitempty"`
	MaskEShare        []uint64   `json:"mask_e_share,omitempty"`
	State             string     `json:"state"`
}

type debugAttentionRunStats struct {
	ScoreBeaverMultiplications int
	ValueBeaverMultiplications int
	OpenedScoreMasks           int
	OpenedValueMasks           int
}

type debugTransformerBlockRun struct {
	OutputShares             [][][]uint64
	AttentionStats           debugAttentionRunStats
	Norm1Duration            time.Duration
	AttentionDuration        time.Duration
	Norm2Duration            time.Duration
	MLPDuration              time.Duration
	TotalDuration            time.Duration
	PublicLinearNodeSessions int
}

type debugTokenGenerationInputs struct {
	PromptTokenIDs []int
	Vocab          []string
	Embedding      [][]uint64
	Wq             [][]uint64
	Wk             [][]uint64
	Wv             [][]uint64
	MLPW1          [][]uint64
	MLPW2          [][]uint64
	LMHead         [][]uint64
	FloatEmbedding [][]float64
	FloatWq        [][]float64
	FloatWk        [][]float64
	FloatWv        [][]float64
	FloatMLPW1     [][]float64
	FloatMLPW2     [][]float64
	FloatLMHead    [][]float64
	RMS1Weight     []float64
	RMS2Weight     []float64
}

type debugSmallModelLayerInputs struct {
	Wq         [][]uint64
	Wk         [][]uint64
	Wv         [][]uint64
	MLPW1      [][]uint64
	MLPW2      [][]uint64
	FloatWq    [][]float64
	FloatWk    [][]float64
	FloatWv    [][]float64
	FloatMLPW1 [][]float64
	FloatMLPW2 [][]float64
	RMS1Weight []float64
	RMS2Weight []float64
}

type debugSmallModelInputs struct {
	ModelName      string
	PromptTokenIDs []int
	Vocab          []string
	Embedding      [][]uint64
	LMHead         [][]uint64
	Layers         []debugSmallModelLayerInputs
	FloatEmbedding [][]float64
	FloatLMHead    [][]float64
	RMSEpsilon     float64
}

type debugSmallModelLayerConfig struct {
	Wq         [][]float64 `json:"wq"`
	Wk         [][]float64 `json:"wk"`
	Wv         [][]float64 `json:"wv"`
	MLPW1      [][]float64 `json:"mlp_w1"`
	MLPW2      [][]float64 `json:"mlp_w2"`
	RMS1Weight []float64   `json:"rms1_weight"`
	RMS2Weight []float64   `json:"rms2_weight"`
}

type debugSmallModelConfig struct {
	ModelName  string                       `json:"model_name"`
	Prompt     string                       `json:"prompt"`
	Vocab      []string                     `json:"vocab"`
	Embedding  [][]float64                  `json:"embedding"`
	LMHead     [][]float64                  `json:"lm_head"`
	Layers     []debugSmallModelLayerConfig `json:"layers"`
	RMSEpsilon *float64                     `json:"rms_epsilon"`
}

type smallModelLayerMetrics struct {
	Layer                      int
	Duration                   time.Duration
	Norm1Duration              time.Duration
	AttentionDuration          time.Duration
	Norm2Duration              time.Duration
	MLPDuration                time.Duration
	ScoreBeaverMultiplications int
	ValueBeaverMultiplications int
	OpenedMasks                int
	PublicLinearNodeSessions   int
	EstimatedOnlineBytes       int
	KVCacheKeys                int
	KVCacheValues              int
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func run() error {
	var routerURL string
	var attestationURL string
	var publicKeyHex string
	var model string
	var nodeAURL string
	var nodeBURL string
	var sessionID string
	var operation string
	var secret int64
	var vectorCSV string
	var leftCSV string
	var rightCSV string
	var weightsJSON string
	var mlpW1JSON string
	var mlpW2JSON string
	var attentionXJSON string
	var attentionWqJSON string
	var attentionWkJSON string
	var attentionWvJSON string
	var transformerXJSON string
	var transformerWqJSON string
	var transformerWkJSON string
	var transformerWvJSON string
	var transformerMLPW1JSON string
	var transformerMLPW2JSON string
	var transformerRMS1JSON string
	var transformerRMS2JSON string
	var transformerRMSEpsilon float64
	var tokenPrompt string
	var tokenVocabCSV string
	var tokenEmbeddingJSON string
	var tokenLMHeadJSON string
	var tokenGenerateSteps int64
	var smallModelConfigPath string
	var smallModelProfile string
	var smallModelLayers int64
	var fixedScaleBits uint
	var maxAbsErrorLimit float64
	var modulus int64
	var timeout time.Duration
	var manifestWait time.Duration
	var skipAttestation bool

	flag.StringVar(&routerURL, "router-url", envDefault("OPENPCC_ROUTER_URL", "http://localhost:3600"), "OpenPCC Router base URL")
	flag.StringVar(&attestationURL, "attestation-url", envDefault("OPENPCC_ATTESTATION_URL", "http://localhost:3300"), "remote attestation service base URL")
	flag.StringVar(&publicKeyHex, "attestation-public-key", os.Getenv("OPENPCC_ATTESTATION_PUBLIC_KEY_HEX"), "remote attestation signing public key hex")
	flag.StringVar(&model, "model", envDefault("QWEN_MODEL", "two-party-secret-sharing-demo"), "model tag to require")
	flag.StringVar(&nodeAURL, "node-a-url", os.Getenv("OPENPCC_PARTY_A_URL"), "legacy fallback party A node base URL for _2pc calls when manifests do not include endpoints")
	flag.StringVar(&nodeBURL, "node-b-url", os.Getenv("OPENPCC_PARTY_B_URL"), "legacy fallback party B node base URL for _2pc calls when manifests do not include endpoints")
	flag.StringVar(&sessionID, "session-id", "", "session id; defaults to a uuidv7")
	flag.StringVar(&operation, "operation", envDefault("OPENPCC_TWO_PARTY_OPERATION", "identity"), "two-party operation: identity, public_linear, debug_mlp, beaver_mul, debug_attention, debug_transformer, debug_token_gen, or debug_small_model")
	flag.Int64Var(&secret, "secret", envInt64Default("OPENPCC_TWO_PARTY_SECRET", 12345), "integer secret to split for the phase-1 identity demo")
	flag.StringVar(&vectorCSV, "vector", envDefault("OPENPCC_TWO_PARTY_VECTOR", "17,19"), "comma-separated vector for public_linear or debug_mlp")
	flag.StringVar(&leftCSV, "left", envDefault("OPENPCC_TWO_PARTY_LEFT", "3,5,8"), "comma-separated left vector for beaver_mul")
	flag.StringVar(&rightCSV, "right", envDefault("OPENPCC_TWO_PARTY_RIGHT", "7,11,13"), "comma-separated right vector for beaver_mul")
	flag.StringVar(&weightsJSON, "weights", envDefault("OPENPCC_TWO_PARTY_WEIGHTS", "[[2,3,5],[7,11,13]]"), "JSON uint64 matrix for public_linear")
	flag.StringVar(&mlpW1JSON, "mlp-w1", envDefault("OPENPCC_TWO_PARTY_MLP_W1", "[[0.5,-0.25,0.75],[1,0.5,-0.5]]"), "JSON float matrix for debug_mlp first public linear layer")
	flag.StringVar(&mlpW2JSON, "mlp-w2", envDefault("OPENPCC_TWO_PARTY_MLP_W2", "[[0.25,-0.5],[0.75,0.25],[-0.5,1]]"), "JSON float matrix for debug_mlp second public linear layer")
	flag.StringVar(&attentionXJSON, "attention-x", os.Getenv("OPENPCC_TWO_PARTY_ATTENTION_X"), "JSON float matrix for debug_attention input X; defaults to seq_len=4, hidden=16")
	flag.StringVar(&attentionWqJSON, "attention-wq", os.Getenv("OPENPCC_TWO_PARTY_ATTENTION_WQ"), "JSON float matrix for debug_attention public Wq; defaults to hidden=16")
	flag.StringVar(&attentionWkJSON, "attention-wk", os.Getenv("OPENPCC_TWO_PARTY_ATTENTION_WK"), "JSON float matrix for debug_attention public Wk; defaults to hidden=16")
	flag.StringVar(&attentionWvJSON, "attention-wv", os.Getenv("OPENPCC_TWO_PARTY_ATTENTION_WV"), "JSON float matrix for debug_attention public Wv; defaults to hidden=16")
	flag.StringVar(&transformerXJSON, "transformer-x", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_X"), "JSON float matrix for debug_transformer input X; defaults to seq_len=4 hidden=16")
	flag.StringVar(&transformerWqJSON, "transformer-wq", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_WQ"), "JSON float matrix for debug_transformer public Wq; defaults to hidden=16")
	flag.StringVar(&transformerWkJSON, "transformer-wk", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_WK"), "JSON float matrix for debug_transformer public Wk; defaults to hidden=16")
	flag.StringVar(&transformerWvJSON, "transformer-wv", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_WV"), "JSON float matrix for debug_transformer public Wv; defaults to hidden=16")
	flag.StringVar(&transformerMLPW1JSON, "transformer-mlp-w1", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W1"), "JSON float matrix for debug_transformer first MLP public linear layer; defaults to hidden x 2hidden")
	flag.StringVar(&transformerMLPW2JSON, "transformer-mlp-w2", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W2"), "JSON float matrix for debug_transformer second MLP public linear layer; defaults to 2hidden x hidden")
	flag.StringVar(&transformerRMS1JSON, "transformer-rms1-weight", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_RMS1_WEIGHT"), "comma-separated or JSON float vector for debug_transformer first RMSNorm weight; defaults to ones")
	flag.StringVar(&transformerRMS2JSON, "transformer-rms2-weight", os.Getenv("OPENPCC_TWO_PARTY_TRANSFORMER_RMS2_WEIGHT"), "comma-separated or JSON float vector for debug_transformer second RMSNorm weight; defaults to ones")
	flag.Float64Var(&transformerRMSEpsilon, "transformer-rms-epsilon", envFloat64Default("OPENPCC_TWO_PARTY_TRANSFORMER_RMS_EPSILON", twopc.DebugRMSNormDefaultEpsilon), "debug_transformer RMSNorm epsilon")
	flag.StringVar(&tokenPrompt, "token-prompt", envDefault("OPENPCC_TWO_PARTY_TOKEN_PROMPT", "red blue"), "space-separated plaintext prompt tokens for debug_token_gen")
	flag.StringVar(&tokenVocabCSV, "token-vocab", envDefault("OPENPCC_TWO_PARTY_TOKEN_VOCAB", "<bos>,red,blue,green,bright,."), "comma-separated or JSON token vocabulary for debug_token_gen")
	flag.StringVar(&tokenEmbeddingJSON, "token-embedding", os.Getenv("OPENPCC_TWO_PARTY_TOKEN_EMBEDDING"), "JSON float matrix for debug_token_gen public embedding weights; defaults to vocab x 4")
	flag.StringVar(&tokenLMHeadJSON, "token-lm-head", os.Getenv("OPENPCC_TWO_PARTY_TOKEN_LM_HEAD"), "JSON float matrix for debug_token_gen public LM head; defaults to hidden x vocab")
	flag.Int64Var(&tokenGenerateSteps, "generate-tokens", envInt64Default("OPENPCC_TWO_PARTY_GENERATE_TOKENS", 4), "number of greedy tokens to generate for debug_token_gen, 2 through 8")
	flag.StringVar(&smallModelConfigPath, "small-model-config", os.Getenv("OPENPCC_TWO_PARTY_SMALL_MODEL_CONFIG"), "JSON file containing phase-8 small-model weights; if empty, a deterministic profile is generated")
	flag.StringVar(&smallModelProfile, "small-model-profile", envDefault("OPENPCC_TWO_PARTY_SMALL_MODEL_PROFILE", "tiny-2layer"), "phase-8 generated profile name when -small-model-config is empty")
	flag.Int64Var(&smallModelLayers, "small-model-layers", envInt64Default("OPENPCC_TWO_PARTY_SMALL_MODEL_LAYERS", 2), "number of generated transformer layers for debug_small_model")
	flag.UintVar(&fixedScaleBits, "fixed-scale-bits", uint(envInt64Default("OPENPCC_FIXED_SCALE_BITS", 0)), "if non-zero, parse public_linear vector/weights as fixed-point floats with this many fractional bits")
	flag.Float64Var(&maxAbsErrorLimit, "max-abs-error", envFloat64Default("OPENPCC_TWO_PARTY_MAX_ABS_ERROR", 1.0/16.0), "fail debug_mlp or debug_attention when fixed-point output differs from plaintext baseline by more than this value")
	flag.Int64Var(&modulus, "modulus", envInt64Default("OPENPCC_SHARE_MODULUS", 2147483647), "additive sharing modulus")
	flag.DurationVar(&timeout, "timeout", 30*time.Second, "coordinator timeout")
	flag.DurationVar(&manifestWait, "manifest-wait", 30*time.Second, "how long to wait for two matching router manifests")
	flag.BoolVar(&skipAttestation, "skip-attestation", envEnabled("OPENPCC_TWO_PARTY_SKIP_ATTESTATION"), "skip remote attestation after querying router manifests")
	flag.Parse()

	vectorFlagSet := false
	maxAbsErrorFlagSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "vector" {
			vectorFlagSet = true
		}
		if f.Name == "max-abs-error" {
			maxAbsErrorFlagSet = true
		}
	})
	if operation == "debug_mlp" && !vectorFlagSet && os.Getenv("OPENPCC_TWO_PARTY_VECTOR") == "" {
		vectorCSV = "0.5,-1"
	}
	if operation == "debug_small_model" && !maxAbsErrorFlagSet && os.Getenv("OPENPCC_TWO_PARTY_MAX_ABS_ERROR") == "" {
		maxAbsErrorLimit = 2.0
	}

	if modulus <= 1 {
		return errors.New("modulus must be greater than 1")
	}
	if sessionID == "" {
		id, err := uuidv7.New()
		if err != nil {
			return fmt.Errorf("failed to generate session id: %w", err)
		}
		sessionID = id.String()
	}
	if publicKeyHex == "" {
		publicKeyHex = remote.DevPublicKeyHex()
	}
	publicKey, err := decodeEd25519PublicKey(publicKeyHex)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	queryTags, err := tags.FromSlice([]string{"llm", "model=" + model})
	if err != nil {
		return fmt.Errorf("invalid query tags: %w", err)
	}

	manifests, err := waitForManifests(ctx, routerURL, queryTags, 2, manifestWait)
	if err != nil {
		return err
	}
	if len(manifests) < 2 {
		return fmt.Errorf("router returned %d matching node(s), need at least 2", len(manifests))
	}

	verified := 0
	for _, manifest := range manifests[:2] {
		if skipAttestation {
			verified++
			continue
		}
		if _, err := attestManifest(ctx, attestationURL, publicKey, manifest); err != nil {
			return fmt.Errorf("remote attestation failed for node %s: %w", manifest.ID, err)
		}
		verified++
	}
	if verified < 2 {
		return fmt.Errorf("%d node(s) passed remote attestation, need 2", verified)
	}

	nodeURLs, endpointSource, err := selectTwoPartyNodeURLs(manifests[:2], nodeAURL, nodeBURL)
	if err != nil {
		return err
	}

	switch operation {
	case "identity":
		return runIdentityDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, secret, modulus)
	case "public_linear":
		return runPublicLinearDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, vectorCSV, weightsJSON, fixedScaleBits, modulus)
	case "debug_mlp":
		if fixedScaleBits == 0 {
			fixedScaleBits = 8
		}
		return runDebugMLPDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, vectorCSV, mlpW1JSON, mlpW2JSON, fixedScaleBits, maxAbsErrorLimit, modulus)
	case "beaver_mul":
		return runBeaverMulDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, leftCSV, rightCSV, modulus)
	case "debug_attention":
		if fixedScaleBits == 0 {
			fixedScaleBits = 12
		}
		return runDebugAttentionDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, attentionXJSON, attentionWqJSON, attentionWkJSON, attentionWvJSON, fixedScaleBits, maxAbsErrorLimit, modulus)
	case "debug_transformer":
		if fixedScaleBits == 0 {
			fixedScaleBits = 12
		}
		return runDebugTransformerDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, transformerXJSON, transformerWqJSON, transformerWkJSON, transformerWvJSON, transformerMLPW1JSON, transformerMLPW2JSON, transformerRMS1JSON, transformerRMS2JSON, transformerRMSEpsilon, fixedScaleBits, maxAbsErrorLimit, modulus)
	case "debug_token_gen":
		if fixedScaleBits == 0 {
			fixedScaleBits = 12
		}
		return runDebugTokenGenerationDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, tokenPrompt, tokenVocabCSV, int(tokenGenerateSteps), tokenEmbeddingJSON, transformerWqJSON, transformerWkJSON, transformerWvJSON, transformerMLPW1JSON, transformerMLPW2JSON, transformerRMS1JSON, transformerRMS2JSON, tokenLMHeadJSON, transformerRMSEpsilon, fixedScaleBits, maxAbsErrorLimit, modulus)
	case "debug_small_model":
		if fixedScaleBits == 0 {
			fixedScaleBits = 12
		}
		return runDebugSmallModelDemo(ctx, nodeURLs, endpointSource, routerURL, queryTags, verified, skipAttestation, sessionID, smallModelConfigPath, smallModelProfile, tokenPrompt, tokenVocabCSV, int(smallModelLayers), transformerRMSEpsilon, fixedScaleBits, maxAbsErrorLimit, modulus)
	default:
		return fmt.Errorf("unsupported operation %q", operation)
	}
}

func runIdentityDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, secret int64, modulus int64) error {
	normalizedSecret := mod(secret, modulus)
	shareA, shareB, err := makeShares(normalizedSecret, modulus)
	if err != nil {
		return err
	}

	shares := []int64{shareA, shareB}
	outputs := make([]twoPCSessionResponse, 0, 2)
	for i, nodeURL := range nodeURLs {
		if _, err := createSession(ctx, nodeURL, sessionID, modulus, "identity", nil); err != nil {
			return fmt.Errorf("party %d create session: %w", i+1, err)
		}
		if _, err := sendScalarInputShare(ctx, nodeURL, sessionID, shares[i]); err != nil {
			return fmt.Errorf("party %d send input share: %w", i+1, err)
		}
		if _, err := runSession(ctx, nodeURL, sessionID, "identity"); err != nil {
			return fmt.Errorf("party %d run session: %w", i+1, err)
		}
		out, err := getOutputShare(ctx, nodeURL, sessionID)
		if err != nil {
			return fmt.Errorf("party %d get output share: %w", i+1, err)
		}
		outputs = append(outputs, out)
	}

	if outputs[0].OutputShare == nil || outputs[1].OutputShare == nil {
		return errors.New("node output share is missing")
	}
	reconstructed := mod(*outputs[0].OutputShare+*outputs[1].OutputShare, modulus)

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Phase 1 =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: identity\n")
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("modulus: %d\n", modulus)
	fmt.Printf("input secret mod modulus: %d\n", normalizedSecret)
	for i, out := range outputs {
		fmt.Printf("party-%d node=%s state=%s output_share=%d\n", i+1, out.Node, out.State, *out.OutputShare)
	}
	fmt.Printf("reconstructed result: %d\n", reconstructed)
	if reconstructed != normalizedSecret {
		return fmt.Errorf("reconstructed result mismatch: got %d, want %d", reconstructed, normalizedSecret)
	}
	return nil
}

func runDebugMLPDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, vectorCSV string, w1JSON string, w2JSON string, fixedScaleBits uint, maxAbsErrorLimit float64, modulus int64) error {
	vector, w1, w2, floatVector, floatW1, floatW2, err := parseDebugMLPInputs(vectorCSV, w1JSON, w2JSON, fixedScaleBits)
	if err != nil {
		return err
	}
	if maxAbsErrorLimit < 0 || math.IsNaN(maxAbsErrorLimit) || math.IsInf(maxAbsErrorLimit, 0) {
		return fmt.Errorf("max-abs-error must be finite and non-negative, got %v", maxAbsErrorLimit)
	}

	inputShareA, inputShareB, err := makeRingVectorShares(vector)
	if err != nil {
		return err
	}
	inputShares := [][]uint64{inputShareA, inputShareB}

	w1Outputs, err := runPublicLinearOnNodes(ctx, nodeURLs, sessionID+"-w1", modulus, w1, inputShares)
	if err != nil {
		return fmt.Errorf("debug_mlp w1: %w", err)
	}
	hiddenTruncatedShares, err := debugTruncateOutputShares(w1Outputs[0].OutputVectorShare, w1Outputs[1].OutputVectorShare, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_mlp hidden truncate: %w", err)
	}
	hidden := sharesToUint64s(hiddenTruncatedShares)
	activated, err := twopc.DebugCubicActivationPlain(hidden, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_mlp activation: %w", err)
	}
	activationShareA, activationShareB, err := makeRingVectorShares(activated)
	if err != nil {
		return err
	}
	activationShares := [][]uint64{activationShareA, activationShareB}

	w2Outputs, err := runPublicLinearOnNodes(ctx, nodeURLs, sessionID+"-w2", modulus, w2, activationShares)
	if err != nil {
		return fmt.Errorf("debug_mlp w2: %w", err)
	}
	projectedTruncatedShares, err := debugTruncateOutputShares(w2Outputs[0].OutputVectorShare, w2Outputs[1].OutputVectorShare, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_mlp output truncate: %w", err)
	}
	projected := sharesToUint64s(projectedTruncatedShares)
	if len(projected) != len(vector) {
		return fmt.Errorf("debug_mlp projected length %d does not match residual length %d", len(projected), len(vector))
	}
	finalEncoded := make([]uint64, len(projected))
	for i := range finalEncoded {
		finalEncoded[i] = projected[i] + vector[i]
	}
	decoded := twopc.DecodeFixedVector(finalEncoded, fixedScaleBits)
	baseline, err := twopc.DebugPublicWeightMLPFloatPlain(floatVector, floatW1, floatW2)
	if err != nil {
		return err
	}
	maxErr := maxAbsError(decoded, baseline)

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Debug MLP Block =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: debug_mlp\n")
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("ring: Z/2^64Z\n")
	fmt.Printf("fixed scale bits: %d\n", fixedScaleBits)
	fmt.Printf("debug activation: f(x)=%.6f*x+%.6f*x^3; insecure coordinator-side reconstruct/reshare\n", twopc.DebugCubicActivationLinearCoeff, twopc.DebugCubicActivationCubicCoeff)
	fmt.Printf("input vector: %v\n", floatVector)
	fmt.Printf("w1: %v\n", floatW1)
	fmt.Printf("w2: %v\n", floatW2)
	for i, out := range w1Outputs {
		fmt.Printf("party-%d w1 node=%s state=%s output_vector_share=%v\n", i+1, out.Node, out.State, out.OutputVectorShare)
	}
	for i, out := range w2Outputs {
		fmt.Printf("party-%d w2 node=%s state=%s output_vector_share=%v\n", i+1, out.Node, out.State, out.OutputVectorShare)
	}
	fmt.Printf("decoded result: %v\n", decoded)
	fmt.Printf("plaintext baseline: %v\n", baseline)
	fmt.Printf("max abs error: %.8f\n", maxErr)
	fmt.Printf("max abs error limit: %.8f\n", maxAbsErrorLimit)
	if maxErr > maxAbsErrorLimit {
		return fmt.Errorf("debug_mlp max abs error %.8f exceeds limit %.8f", maxErr, maxAbsErrorLimit)
	}
	return nil
}

func runPublicLinearDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, vectorCSV string, weightsJSON string, fixedScaleBits uint, modulus int64) error {
	vector, weights, floatVector, floatWeights, err := parsePublicLinearInputs(vectorCSV, weightsJSON, fixedScaleBits)
	if err != nil {
		return err
	}
	if len(vector) != len(weights) {
		return fmt.Errorf("vector length %d does not match weight rows %d", len(vector), len(weights))
	}

	shareA, shareB, err := makeRingVectorShares(vector)
	if err != nil {
		return err
	}

	vectorShares := [][]uint64{shareA, shareB}
	outputs := make([]twoPCSessionResponse, 0, 2)
	for i, nodeURL := range nodeURLs {
		if _, err := createSession(ctx, nodeURL, sessionID, modulus, "public_linear", weights); err != nil {
			return fmt.Errorf("party %d create session: %w", i+1, err)
		}
		if _, err := sendVectorInputShare(ctx, nodeURL, sessionID, vectorShares[i]); err != nil {
			return fmt.Errorf("party %d send vector input share: %w", i+1, err)
		}
		if _, err := runSession(ctx, nodeURL, sessionID, "public_linear"); err != nil {
			return fmt.Errorf("party %d run session: %w", i+1, err)
		}
		out, err := getOutputShare(ctx, nodeURL, sessionID)
		if err != nil {
			return fmt.Errorf("party %d get output share: %w", i+1, err)
		}
		outputs = append(outputs, out)
	}

	if len(outputs[0].OutputVectorShare) == 0 || len(outputs[1].OutputVectorShare) == 0 {
		return errors.New("node output vector share is missing")
	}
	if len(outputs[0].OutputVectorShare) != len(outputs[1].OutputVectorShare) {
		return fmt.Errorf("output vector share lengths differ: %d vs %d", len(outputs[0].OutputVectorShare), len(outputs[1].OutputVectorShare))
	}
	reconstructed := make([]uint64, len(outputs[0].OutputVectorShare))
	for i := range reconstructed {
		reconstructed[i] = outputs[0].OutputVectorShare[i] + outputs[1].OutputVectorShare[i]
	}

	baseline, err := twopc.PublicMatMulPlain(vector, weights)
	if err != nil {
		return err
	}
	if fixedScaleBits == 0 && !sameUint64Slice(reconstructed, baseline) {
		return fmt.Errorf("reconstructed public_linear mismatch: got %v, want %v", reconstructed, baseline)
	}
	var truncated []uint64
	var decoded []float64
	var floatBaseline []float64
	var maxErr float64
	if fixedScaleBits > 0 {
		truncatedShares, err := debugTruncateOutputShares(outputs[0].OutputVectorShare, outputs[1].OutputVectorShare, fixedScaleBits)
		if err != nil {
			return err
		}
		truncated = sharesToUint64s(truncatedShares)
		decoded = twopc.DecodeFixedVector(truncated, fixedScaleBits)
		floatBaseline, err = publicMatMulFloatPlain(floatVector, floatWeights)
		if err != nil {
			return err
		}
		maxErr = maxAbsError(decoded, floatBaseline)
	}

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Public Linear =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: public_linear\n")
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("ring: Z/2^64Z\n")
	if fixedScaleBits > 0 {
		fmt.Printf("fixed scale bits: %d\n", fixedScaleBits)
		fmt.Printf("input vector: %v\n", floatVector)
		fmt.Printf("weights: %v\n", floatWeights)
	} else {
		fmt.Printf("input vector: %v\n", vector)
		fmt.Printf("weights: %v\n", weights)
	}
	for i, out := range outputs {
		fmt.Printf("party-%d node=%s state=%s output_vector_share=%v\n", i+1, out.Node, out.State, out.OutputVectorShare)
	}
	fmt.Printf("reconstructed result: %v\n", reconstructed)
	if fixedScaleBits > 0 {
		fmt.Printf("debug truncated result: %v\n", truncated)
		fmt.Printf("decoded result: %v\n", decoded)
		fmt.Printf("plaintext baseline: %v\n", floatBaseline)
		fmt.Printf("max abs error: %.8f\n", maxErr)
	} else {
		fmt.Printf("plaintext baseline: %v\n", baseline)
	}
	return nil
}

func runBeaverMulDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, leftCSV string, rightCSV string, modulus int64) error {
	left, err := parseUint64CSV(leftCSV)
	if err != nil {
		return fmt.Errorf("left: %w", err)
	}
	right, err := parseUint64CSV(rightCSV)
	if err != nil {
		return fmt.Errorf("right: %w", err)
	}
	if len(left) != len(right) {
		return fmt.Errorf("left and right vector lengths differ: %d vs %d", len(left), len(right))
	}

	leftA, leftB, err := makeRingVectorShares(left)
	if err != nil {
		return err
	}
	rightA, rightB, err := makeRingVectorShares(right)
	if err != nil {
		return err
	}
	tripleA, tripleB, tripleC, err := makeBeaverTripleVectorShares(len(left))
	if err != nil {
		return err
	}

	leftShares := [][]uint64{leftA, leftB}
	rightShares := [][]uint64{rightA, rightB}
	maskOutputs := make([]twoPCSessionResponse, 0, 2)
	for i, nodeURL := range nodeURLs {
		if _, err := createSession(ctx, nodeURL, sessionID, modulus, "beaver_mul", nil); err != nil {
			return fmt.Errorf("party %d create session: %w", i+1, err)
		}
		if _, err := sendBeaverInputShare(ctx, nodeURL, sessionID, leftShares[i], rightShares[i], tripleA[i], tripleB[i], tripleC[i], i == 0); err != nil {
			return fmt.Errorf("party %d send beaver input share: %w", i+1, err)
		}
		out, err := runSession(ctx, nodeURL, sessionID, "beaver_mul")
		if err != nil {
			return fmt.Errorf("party %d run mask round: %w", i+1, err)
		}
		maskOutputs = append(maskOutputs, out)
	}
	if len(maskOutputs[0].MaskDShare) != len(left) || len(maskOutputs[1].MaskDShare) != len(left) {
		return errors.New("node mask d share is missing or wrong length")
	}
	if len(maskOutputs[0].MaskEShare) != len(left) || len(maskOutputs[1].MaskEShare) != len(left) {
		return errors.New("node mask e share is missing or wrong length")
	}

	openedD := make([]uint64, len(left))
	openedE := make([]uint64, len(left))
	for i := range left {
		openedD[i] = maskOutputs[0].MaskDShare[i] + maskOutputs[1].MaskDShare[i]
		openedE[i] = maskOutputs[0].MaskEShare[i] + maskOutputs[1].MaskEShare[i]
	}

	outputs := make([]twoPCSessionResponse, 0, 2)
	for i, nodeURL := range nodeURLs {
		if _, err := sendBeaverOpening(ctx, nodeURL, sessionID, openedD, openedE); err != nil {
			return fmt.Errorf("party %d send beaver opening: %w", i+1, err)
		}
		if _, err := runSession(ctx, nodeURL, sessionID, "beaver_mul"); err != nil {
			return fmt.Errorf("party %d run multiply round: %w", i+1, err)
		}
		out, err := getOutputShare(ctx, nodeURL, sessionID)
		if err != nil {
			return fmt.Errorf("party %d get output share: %w", i+1, err)
		}
		outputs = append(outputs, out)
	}
	if len(outputs[0].OutputVectorShare) != len(left) || len(outputs[1].OutputVectorShare) != len(left) {
		return errors.New("node output vector share is missing or wrong length")
	}

	reconstructed := make([]uint64, len(left))
	baseline := make([]uint64, len(left))
	for i := range left {
		reconstructed[i] = outputs[0].OutputVectorShare[i] + outputs[1].OutputVectorShare[i]
		baseline[i] = left[i] * right[i]
	}
	if !sameUint64Slice(reconstructed, baseline) {
		return fmt.Errorf("reconstructed beaver_mul mismatch: got %v, want %v", reconstructed, baseline)
	}

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Beaver Multiplication =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: beaver_mul\n")
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("ring: Z/2^64Z\n")
	fmt.Printf("triple source: coordinator-generated v1 preprocessing\n")
	fmt.Printf("left vector: %v\n", left)
	fmt.Printf("right vector: %v\n", right)
	fmt.Printf("opened masked d: %v\n", openedD)
	fmt.Printf("opened masked e: %v\n", openedE)
	for i, out := range outputs {
		fmt.Printf("party-%d node=%s state=%s output_vector_share=%v\n", i+1, out.Node, out.State, out.OutputVectorShare)
	}
	fmt.Printf("reconstructed result: %v\n", reconstructed)
	fmt.Printf("plaintext baseline: %v\n", baseline)
	return nil
}

func runDebugAttentionDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, xJSON string, wqJSON string, wkJSON string, wvJSON string, fixedScaleBits uint, maxAbsErrorLimit float64, modulus int64) error {
	x, wq, wk, wv, floatX, floatWq, floatWk, floatWv, err := parseDebugAttentionInputs(xJSON, wqJSON, wkJSON, wvJSON, fixedScaleBits)
	if err != nil {
		return err
	}
	if maxAbsErrorLimit < 0 || math.IsNaN(maxAbsErrorLimit) || math.IsInf(maxAbsErrorLimit, 0) {
		return fmt.Errorf("max-abs-error must be finite and non-negative, got %v", maxAbsErrorLimit)
	}

	inputShares, err := makeRingMatrixShares(x)
	if err != nil {
		return err
	}
	qShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-q", modulus, wq, inputShares, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_attention q projection: %w", err)
	}
	kShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-k", modulus, wk, inputShares, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_attention k projection: %w", err)
	}
	vShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-v", modulus, wv, inputShares, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_attention v projection: %w", err)
	}

	seqLen := len(x)
	headDim := len(wq[0])
	valueDim := len(wv[0])
	qFlat := flattenUint64MatrixShares(qShares)
	kFlat := flattenUint64MatrixShares(kShares)
	scoreProductShares, scoreOpenedD, scoreOpenedE, err := runBeaverMatMulOnNodes(ctx, nodeURLs, sessionID+"-scores", modulus, qFlat, kFlat, seqLen, headDim, seqLen, true)
	if err != nil {
		return fmt.Errorf("debug_attention QK^T: %w", err)
	}
	scoreShares, err := debugTruncateAndReshareOutputShares(scoreProductShares[0], scoreProductShares[1], fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_attention score truncate: %w", err)
	}
	scoreEncoded, err := reconstructUint64Shares(scoreShares[0], scoreShares[1])
	if err != nil {
		return err
	}
	scoreFloat := twopc.DecodeFixedVector(scoreEncoded, fixedScaleBits)
	scoreScale := math.Sqrt(float64(headDim))
	for i := range scoreFloat {
		scoreFloat[i] /= scoreScale
	}
	probs, err := twopc.DebugSoftmaxFloatPlain(scoreFloat, seqLen, seqLen)
	if err != nil {
		return fmt.Errorf("debug_attention softmax: %w", err)
	}
	probEncoded, err := twopc.EncodeFixedVector(probs, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_attention encode softmax: %w", err)
	}
	probShares, err := makeRingVectorSharePair(probEncoded)
	if err != nil {
		return err
	}

	vFlat := flattenUint64MatrixShares(vShares)
	valueProductShares, valueOpenedD, valueOpenedE, err := runBeaverMatMulOnNodes(ctx, nodeURLs, sessionID+"-values", modulus, probShares, vFlat, seqLen, seqLen, valueDim, false)
	if err != nil {
		return fmt.Errorf("debug_attention PV: %w", err)
	}
	outputShares, err := debugTruncateAndReshareOutputShares(valueProductShares[0], valueProductShares[1], fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_attention output truncate: %w", err)
	}
	outputEncoded, err := reconstructUint64Shares(outputShares[0], outputShares[1])
	if err != nil {
		return err
	}
	decoded := twopc.DecodeFixedVector(outputEncoded, fixedScaleBits)
	baselineMatrix, err := twopc.DebugToyAttentionFloatPlain(floatX, floatWq, floatWk, floatWv)
	if err != nil {
		return err
	}
	baseline := flattenFloatMatrix(baselineMatrix)
	maxErr := maxAbsError(decoded, baseline)

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Debug Toy Attention =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: debug_attention\n")
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("ring: Z/2^64Z\n")
	fmt.Printf("fixed scale bits: %d\n", fixedScaleBits)
	fmt.Printf("shape: seq_len=%d hidden=%d head_dim=%d value_dim=%d\n", seqLen, len(x[0]), headDim, valueDim)
	fmt.Printf("secret matmul: Beaver triples from coordinator-generated v1 preprocessing\n")
	fmt.Printf("debug softmax: insecure coordinator-side score reconstruct/softmax/reshare\n")
	fmt.Printf("debug truncation: insecure coordinator-side fixed-point truncate/reshare\n")
	fmt.Printf("score beaver scalar multiplications: %d\n", len(scoreOpenedD))
	fmt.Printf("value beaver scalar multiplications: %d\n", len(valueOpenedD))
	fmt.Printf("opened score masked d/e lengths: %d/%d\n", len(scoreOpenedD), len(scoreOpenedE))
	fmt.Printf("opened value masked d/e lengths: %d/%d\n", len(valueOpenedD), len(valueOpenedE))
	fmt.Printf("decoded result: %v\n", decoded)
	fmt.Printf("plaintext baseline: %v\n", baseline)
	fmt.Printf("max abs error: %.8f\n", maxErr)
	fmt.Printf("max abs error limit: %.8f\n", maxAbsErrorLimit)
	if maxErr > maxAbsErrorLimit {
		return fmt.Errorf("debug_attention max abs error %.8f exceeds limit %.8f", maxErr, maxAbsErrorLimit)
	}
	return nil
}

func runDebugTransformerDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, xJSON string, wqJSON string, wkJSON string, wvJSON string, mlpW1JSON string, mlpW2JSON string, rms1JSON string, rms2JSON string, rmsEpsilon float64, fixedScaleBits uint, maxAbsErrorLimit float64, modulus int64) error {
	x, wq, wk, wv, mlpW1, mlpW2, floatX, floatWq, floatWk, floatWv, floatMLPW1, floatMLPW2, rms1Weight, rms2Weight, err := parseDebugTransformerInputs(xJSON, wqJSON, wkJSON, wvJSON, mlpW1JSON, mlpW2JSON, rms1JSON, rms2JSON, fixedScaleBits)
	if err != nil {
		return err
	}
	if rmsEpsilon < 0 || math.IsNaN(rmsEpsilon) || math.IsInf(rmsEpsilon, 0) {
		return fmt.Errorf("transformer RMS epsilon must be finite and non-negative, got %v", rmsEpsilon)
	}
	if maxAbsErrorLimit < 0 || math.IsNaN(maxAbsErrorLimit) || math.IsInf(maxAbsErrorLimit, 0) {
		return fmt.Errorf("max-abs-error must be finite and non-negative, got %v", maxAbsErrorLimit)
	}

	inputShares, err := makeRingMatrixShares(x)
	if err != nil {
		return err
	}
	blockRun, err := runDebugTransformerBlockOnMatrixShares(ctx, nodeURLs, sessionID+"-block", modulus, inputShares, wq, wk, wv, mlpW1, mlpW2, rms1Weight, rms2Weight, rmsEpsilon, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("debug_transformer block: %w", err)
	}
	finalFlatShares := flattenUint64MatrixShares(blockRun.OutputShares)
	finalEncoded, err := reconstructUint64Shares(finalFlatShares[0], finalFlatShares[1])
	if err != nil {
		return err
	}
	decoded := twopc.DecodeFixedVector(finalEncoded, fixedScaleBits)
	baselineMatrix, err := twopc.DebugTinyTransformerBlockFloatPlain(floatX, floatWq, floatWk, floatWv, floatMLPW1, floatMLPW2, rms1Weight, rms2Weight, rmsEpsilon)
	if err != nil {
		return err
	}
	baseline := flattenFloatMatrix(baselineMatrix)
	maxErr := maxAbsError(decoded, baseline)

	seqLen := len(x)
	hidden := len(x[0])
	mlpHidden := len(mlpW1[0])

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Debug Tiny Transformer Block =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: debug_transformer\n")
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("ring: Z/2^64Z\n")
	fmt.Printf("fixed scale bits: %d\n", fixedScaleBits)
	fmt.Printf("shape: seq_len=%d hidden=%d head_dim=%d value_dim=%d mlp_hidden=%d\n", seqLen, hidden, len(wq[0]), len(wv[0]), mlpHidden)
	fmt.Printf("debug RMSNorm: insecure coordinator-side reconstruct/inv-sqrt/reshare, epsilon=%g\n", rmsEpsilon)
	fmt.Printf("debug softmax: insecure coordinator-side score reconstruct/softmax/reshare\n")
	fmt.Printf("debug activation: f(x)=%.6f*x+%.6f*x^3; insecure coordinator-side reconstruct/reshare\n", twopc.DebugCubicActivationLinearCoeff, twopc.DebugCubicActivationCubicCoeff)
	fmt.Printf("debug truncation: insecure coordinator-side fixed-point truncate/reshare\n")
	fmt.Printf("secret matmul: Beaver triples from coordinator-generated v1 preprocessing\n")
	fmt.Printf("score beaver scalar multiplications: %d\n", blockRun.AttentionStats.ScoreBeaverMultiplications)
	fmt.Printf("value beaver scalar multiplications: %d\n", blockRun.AttentionStats.ValueBeaverMultiplications)
	fmt.Printf("opened beaver masks: score=%d value=%d\n", blockRun.AttentionStats.OpenedScoreMasks, blockRun.AttentionStats.OpenedValueMasks)
	fmt.Printf("public_linear node sessions: %d rows x 2 parties\n", blockRun.PublicLinearNodeSessions)
	fmt.Printf("timing: norm1=%s attention=%s norm2=%s mlp=%s total=%s\n", blockRun.Norm1Duration, blockRun.AttentionDuration, blockRun.Norm2Duration, blockRun.MLPDuration, blockRun.TotalDuration)
	fmt.Printf("decoded result: %v\n", decoded)
	fmt.Printf("plaintext baseline: %v\n", baseline)
	fmt.Printf("max abs error: %.8f\n", maxErr)
	fmt.Printf("max abs error limit: %.8f\n", maxAbsErrorLimit)
	if maxErr > maxAbsErrorLimit {
		return fmt.Errorf("debug_transformer max abs error %.8f exceeds limit %.8f", maxErr, maxAbsErrorLimit)
	}
	return nil
}

func runDebugTokenGenerationDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, prompt string, vocabRaw string, generateSteps int, embeddingJSON string, wqJSON string, wkJSON string, wvJSON string, mlpW1JSON string, mlpW2JSON string, rms1JSON string, rms2JSON string, lmHeadJSON string, rmsEpsilon float64, fixedScaleBits uint, maxAbsErrorLimit float64, modulus int64) error {
	inputs, err := parseDebugTokenGenerationInputs(prompt, vocabRaw, generateSteps, embeddingJSON, wqJSON, wkJSON, wvJSON, mlpW1JSON, mlpW2JSON, rms1JSON, rms2JSON, lmHeadJSON, fixedScaleBits)
	if err != nil {
		return err
	}
	if rmsEpsilon < 0 || math.IsNaN(rmsEpsilon) || math.IsInf(rmsEpsilon, 0) {
		return fmt.Errorf("token generation RMS epsilon must be finite and non-negative, got %v", rmsEpsilon)
	}
	if maxAbsErrorLimit < 0 || math.IsNaN(maxAbsErrorLimit) || math.IsInf(maxAbsErrorLimit, 0) {
		return fmt.Errorf("max-abs-error must be finite and non-negative, got %v", maxAbsErrorLimit)
	}

	plaintextGenerated, plaintextLogitsByStep, err := twopc.DebugTinyTokenGenerateFloatPlain(inputs.PromptTokenIDs, generateSteps, inputs.FloatEmbedding, inputs.FloatWq, inputs.FloatWk, inputs.FloatWv, inputs.FloatMLPW1, inputs.FloatMLPW2, inputs.FloatLMHead, inputs.RMS1Weight, inputs.RMS2Weight, rmsEpsilon)
	if err != nil {
		return err
	}

	sequence := append([]int(nil), inputs.PromptTokenIDs...)
	generated := make([]int, 0, generateSteps)
	decodedLogitsByStep := make([][]float64, 0, generateSteps)
	var maxLogitErr float64
	var totalBlockDuration time.Duration
	var totalLMHeadDuration time.Duration
	var totalScoreBeavers int
	var totalValueBeavers int
	var totalOpenedMasks int
	var totalPublicLinearSessions int

	for step := 0; step < generateSteps; step++ {
		contextEncoded, err := tokenSequenceEmbeddings(sequence, inputs.Embedding)
		if err != nil {
			return fmt.Errorf("step %d embedding: %w", step, err)
		}
		inputShares, err := makeRingMatrixShares(contextEncoded)
		if err != nil {
			return err
		}

		blockRun, err := runDebugTransformerBlockOnMatrixShares(ctx, nodeURLs, fmt.Sprintf("%s-token-%d-block", sessionID, step), modulus, inputShares, inputs.Wq, inputs.Wk, inputs.Wv, inputs.MLPW1, inputs.MLPW2, inputs.RMS1Weight, inputs.RMS2Weight, rmsEpsilon, fixedScaleBits)
		if err != nil {
			return fmt.Errorf("step %d transformer block: %w", step, err)
		}
		totalBlockDuration += blockRun.TotalDuration
		totalScoreBeavers += blockRun.AttentionStats.ScoreBeaverMultiplications
		totalValueBeavers += blockRun.AttentionStats.ValueBeaverMultiplications
		totalOpenedMasks += blockRun.AttentionStats.OpenedScoreMasks + blockRun.AttentionStats.OpenedValueMasks
		totalPublicLinearSessions += blockRun.PublicLinearNodeSessions

		lastRow := len(blockRun.OutputShares[0]) - 1
		lastHiddenShares := [][]uint64{blockRun.OutputShares[0][lastRow], blockRun.OutputShares[1][lastRow]}
		lmHeadStarted := time.Now()
		logitOutputs, err := runPublicLinearOnNodes(ctx, nodeURLs, fmt.Sprintf("%s-token-%d-lm-head", sessionID, step), modulus, inputs.LMHead, lastHiddenShares)
		if err != nil {
			return fmt.Errorf("step %d lm head: %w", step, err)
		}
		logitTruncatedShares, err := debugTruncateOutputShares(logitOutputs[0].OutputVectorShare, logitOutputs[1].OutputVectorShare, fixedScaleBits)
		if err != nil {
			return fmt.Errorf("step %d lm head truncate: %w", step, err)
		}
		totalLMHeadDuration += time.Since(lmHeadStarted)
		totalPublicLinearSessions++

		logitEncoded := sharesToUint64s(logitTruncatedShares)
		logits := twopc.DecodeFixedVector(logitEncoded, fixedScaleBits)
		decodedLogitsByStep = append(decodedLogitsByStep, logits)
		nextToken := twopc.ArgmaxFloat64(logits)
		generated = append(generated, nextToken)
		sequence = append(sequence, nextToken)

		stepErr := maxAbsError(logits, plaintextLogitsByStep[step])
		if stepErr > maxLogitErr {
			maxLogitErr = stepErr
		}
		if nextToken != plaintextGenerated[step] {
			return fmt.Errorf("step %d generated token mismatch: got %d (%q), want %d (%q); logits=%v plaintext_logits=%v",
				step,
				nextToken,
				tokenName(inputs.Vocab, nextToken),
				plaintextGenerated[step],
				tokenName(inputs.Vocab, plaintextGenerated[step]),
				logits,
				plaintextLogitsByStep[step])
		}
	}
	if maxLogitErr > maxAbsErrorLimit {
		return fmt.Errorf("debug_token_gen max logit abs error %.8f exceeds limit %.8f", maxLogitErr, maxAbsErrorLimit)
	}

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Debug Tiny Token Generation =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: debug_token_gen\n")
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("ring: Z/2^64Z\n")
	fmt.Printf("fixed scale bits: %d\n", fixedScaleBits)
	fmt.Printf("prompt tokens: %v\n", tokenNames(inputs.Vocab, inputs.PromptTokenIDs))
	fmt.Printf("generated tokens: %v\n", tokenNames(inputs.Vocab, generated))
	fmt.Printf("plaintext generated tokens: %v\n", tokenNames(inputs.Vocab, plaintextGenerated))
	fmt.Printf("shape: vocab=%d hidden=%d generated=%d\n", len(inputs.Vocab), len(inputs.Embedding[0]), generateSteps)
	fmt.Printf("tokenizer: plaintext coordinator-side whitespace lookup\n")
	fmt.Printf("embedding/lm head: public weights; logits reconstructed at coordinator for greedy argmax\n")
	fmt.Printf("debug RMSNorm: insecure coordinator-side reconstruct/inv-sqrt/reshare, epsilon=%g\n", rmsEpsilon)
	fmt.Printf("debug softmax: insecure coordinator-side score reconstruct/softmax/reshare\n")
	fmt.Printf("debug activation: f(x)=%.6f*x+%.6f*x^3; insecure coordinator-side reconstruct/reshare\n", twopc.DebugCubicActivationLinearCoeff, twopc.DebugCubicActivationCubicCoeff)
	fmt.Printf("debug truncation: insecure coordinator-side fixed-point truncate/reshare\n")
	fmt.Printf("secret matmul: Beaver triples from coordinator-generated v1 preprocessing\n")
	fmt.Printf("score beaver scalar multiplications: %d\n", totalScoreBeavers)
	fmt.Printf("value beaver scalar multiplications: %d\n", totalValueBeavers)
	fmt.Printf("opened beaver masks: %d\n", totalOpenedMasks)
	fmt.Printf("public_linear node sessions: %d x 2 parties\n", totalPublicLinearSessions)
	fmt.Printf("timing: transformer_blocks=%s lm_head=%s\n", totalBlockDuration, totalLMHeadDuration)
	fmt.Printf("decoded logits by step: %v\n", decodedLogitsByStep)
	fmt.Printf("plaintext logits by step: %v\n", plaintextLogitsByStep)
	fmt.Printf("max logit abs error: %.8f\n", maxLogitErr)
	fmt.Printf("max abs error limit: %.8f\n", maxAbsErrorLimit)
	return nil
}

func runDebugSmallModelDemo(ctx context.Context, nodeURLs []string, endpointSource string, routerURL string, queryTags tags.Tags, verified int, skipAttestation bool, sessionID string, configPath string, profile string, prompt string, vocabRaw string, layerCount int, rmsEpsilon float64, fixedScaleBits uint, maxAbsErrorLimit float64, modulus int64) error {
	inputs, err := parseDebugSmallModelInputs(configPath, profile, prompt, vocabRaw, layerCount, rmsEpsilon, fixedScaleBits)
	if err != nil {
		return err
	}
	if inputs.RMSEpsilon < 0 || math.IsNaN(inputs.RMSEpsilon) || math.IsInf(inputs.RMSEpsilon, 0) {
		return fmt.Errorf("small model RMS epsilon must be finite and non-negative, got %v", inputs.RMSEpsilon)
	}
	if maxAbsErrorLimit < 0 || math.IsNaN(maxAbsErrorLimit) || math.IsInf(maxAbsErrorLimit, 0) {
		return fmt.Errorf("max-abs-error must be finite and non-negative, got %v", maxAbsErrorLimit)
	}

	floatLayers := make([]twopc.DebugTransformerLayerFloat, len(inputs.Layers))
	for i, layer := range inputs.Layers {
		floatLayers[i] = twopc.DebugTransformerLayerFloat{
			Wq:         layer.FloatWq,
			Wk:         layer.FloatWk,
			Wv:         layer.FloatWv,
			MLPW1:      layer.FloatMLPW1,
			MLPW2:      layer.FloatMLPW2,
			RMS1Weight: layer.RMS1Weight,
			RMS2Weight: layer.RMS2Weight,
		}
	}
	plaintextToken, plaintextLogits, err := twopc.DebugSmallModelSingleTokenFloatPlain(inputs.PromptTokenIDs, inputs.FloatEmbedding, inputs.FloatLMHead, floatLayers, inputs.RMSEpsilon)
	if err != nil {
		return err
	}

	contextEncoded, err := tokenSequenceEmbeddings(inputs.PromptTokenIDs, inputs.Embedding)
	if err != nil {
		return fmt.Errorf("small model embedding: %w", err)
	}
	hiddenShares, err := makeRingMatrixShares(contextEncoded)
	if err != nil {
		return err
	}

	layerMetrics := make([]smallModelLayerMetrics, 0, len(inputs.Layers))
	totalStarted := time.Now()
	for layerIndex, layer := range inputs.Layers {
		run, err := runDebugTransformerBlockOnMatrixShares(ctx, nodeURLs, fmt.Sprintf("%s-small-layer-%d", sessionID, layerIndex), modulus, hiddenShares, layer.Wq, layer.Wk, layer.Wv, layer.MLPW1, layer.MLPW2, layer.RMS1Weight, layer.RMS2Weight, inputs.RMSEpsilon, fixedScaleBits)
		if err != nil {
			return fmt.Errorf("small model layer %d: %w", layerIndex, err)
		}
		headDim := len(layer.Wq[0])
		valueDim := len(layer.Wv[0])
		seqLen := len(hiddenShares[0])
		openedMasks := run.AttentionStats.OpenedScoreMasks + run.AttentionStats.OpenedValueMasks
		layerMetrics = append(layerMetrics, smallModelLayerMetrics{
			Layer:                      layerIndex,
			Duration:                   run.TotalDuration,
			Norm1Duration:              run.Norm1Duration,
			AttentionDuration:          run.AttentionDuration,
			Norm2Duration:              run.Norm2Duration,
			MLPDuration:                run.MLPDuration,
			ScoreBeaverMultiplications: run.AttentionStats.ScoreBeaverMultiplications,
			ValueBeaverMultiplications: run.AttentionStats.ValueBeaverMultiplications,
			OpenedMasks:                openedMasks,
			PublicLinearNodeSessions:   run.PublicLinearNodeSessions,
			EstimatedOnlineBytes:       estimateSmallModelLayerOnlineBytes(run.AttentionStats, seqLen, headDim, valueDim),
			KVCacheKeys:                seqLen * headDim,
			KVCacheValues:              seqLen * valueDim,
		})
		hiddenShares = run.OutputShares
	}
	totalBlockDuration := time.Since(totalStarted)

	lastRow := len(hiddenShares[0]) - 1
	lastHiddenShares := [][]uint64{hiddenShares[0][lastRow], hiddenShares[1][lastRow]}
	lmHeadStarted := time.Now()
	logitOutputs, err := runPublicLinearOnNodes(ctx, nodeURLs, sessionID+"-small-lm-head", modulus, inputs.LMHead, lastHiddenShares)
	if err != nil {
		return fmt.Errorf("small model lm head: %w", err)
	}
	logitTruncatedShares, err := debugTruncateOutputShares(logitOutputs[0].OutputVectorShare, logitOutputs[1].OutputVectorShare, fixedScaleBits)
	if err != nil {
		return fmt.Errorf("small model lm head truncate: %w", err)
	}
	lmHeadDuration := time.Since(lmHeadStarted)
	logitEncoded := sharesToUint64s(logitTruncatedShares)
	logits := twopc.DecodeFixedVector(logitEncoded, fixedScaleBits)
	nextToken := twopc.ArgmaxFloat64(logits)
	maxLogitErr := maxAbsError(logits, plaintextLogits)
	if nextToken != plaintextToken {
		return fmt.Errorf("small model generated token mismatch: got %d (%q), want %d (%q); logits=%v plaintext_logits=%v",
			nextToken,
			tokenName(inputs.Vocab, nextToken),
			plaintextToken,
			tokenName(inputs.Vocab, plaintextToken),
			logits,
			plaintextLogits)
	}
	if maxLogitErr > maxAbsErrorLimit {
		return fmt.Errorf("debug_small_model max logit abs error %.8f exceeds limit %.8f", maxLogitErr, maxAbsErrorLimit)
	}

	totalScoreBeavers := 0
	totalValueBeavers := 0
	totalOpenedMasks := 0
	totalPublicLinearSessions := 1
	totalEstimatedBytes := 0
	totalKVKeys := 0
	totalKVValues := 0
	for _, metric := range layerMetrics {
		totalScoreBeavers += metric.ScoreBeaverMultiplications
		totalValueBeavers += metric.ValueBeaverMultiplications
		totalOpenedMasks += metric.OpenedMasks
		totalPublicLinearSessions += metric.PublicLinearNodeSessions
		totalEstimatedBytes += metric.EstimatedOnlineBytes
		totalKVKeys += metric.KVCacheKeys
		totalKVValues += metric.KVCacheValues
	}

	fmt.Println()
	fmt.Println("===== Two-Party Coordinator Debug Small Model Benchmark =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))
	fmt.Printf("attestation: verified %d/2 nodes", verified)
	if skipAttestation {
		fmt.Print(" (skipped by flag)")
	}
	fmt.Println()
	fmt.Printf("session_id: %s\n", sessionID)
	fmt.Printf("operation: debug_small_model\n")
	fmt.Printf("model profile: %s\n", inputs.ModelName)
	if strings.TrimSpace(configPath) != "" {
		fmt.Printf("weight source: %s\n", configPath)
	} else {
		fmt.Printf("weight source: generated deterministic profile\n")
	}
	fmt.Printf("two-party endpoints: %s\n", endpointSource)
	fmt.Printf("ring: Z/2^64Z\n")
	fmt.Printf("fixed scale bits: %d\n", fixedScaleBits)
	fmt.Printf("prompt tokens: %v\n", tokenNames(inputs.Vocab, inputs.PromptTokenIDs))
	fmt.Printf("generated token: %s\n", tokenName(inputs.Vocab, nextToken))
	fmt.Printf("plaintext generated token: %s\n", tokenName(inputs.Vocab, plaintextToken))
	fmt.Printf("shape: layers=%d seq_len=%d vocab=%d hidden=%d\n", len(inputs.Layers), len(inputs.PromptTokenIDs), len(inputs.Vocab), len(inputs.Embedding[0]))
	fmt.Printf("kv cache structure: per-layer K=[seq_len,head_dim], V=[seq_len,value_dim]; materialized elements keys=%d values=%d\n", totalKVKeys, totalKVValues)
	fmt.Printf("tokenizer: plaintext coordinator-side whitespace lookup\n")
	fmt.Printf("embedding/lm head: public weights; logits reconstructed at coordinator for single-token greedy argmax\n")
	fmt.Printf("debug RMSNorm: insecure coordinator-side reconstruct/inv-sqrt/reshare, epsilon=%g\n", inputs.RMSEpsilon)
	fmt.Printf("debug softmax: insecure coordinator-side score reconstruct/softmax/reshare\n")
	fmt.Printf("debug activation: f(x)=%.6f*x+%.6f*x^3; insecure coordinator-side reconstruct/reshare\n", twopc.DebugCubicActivationLinearCoeff, twopc.DebugCubicActivationCubicCoeff)
	fmt.Printf("debug truncation: insecure coordinator-side fixed-point truncate/reshare\n")
	fmt.Printf("secret matmul: Beaver triples from coordinator-generated v1 preprocessing\n")
	fmt.Printf("benchmark totals: transformer_layers=%s lm_head=%s score_beavers=%d value_beavers=%d opened_masks=%d public_linear_sessions=%d estimated_online_bytes=%d\n",
		totalBlockDuration,
		lmHeadDuration,
		totalScoreBeavers,
		totalValueBeavers,
		totalOpenedMasks,
		totalPublicLinearSessions,
		totalEstimatedBytes)
	for _, metric := range layerMetrics {
		fmt.Printf("layer %d: total=%s norm1=%s attention=%s norm2=%s mlp=%s score_beavers=%d value_beavers=%d opened_masks=%d public_linear_sessions=%d estimated_online_bytes=%d kv_k=%d kv_v=%d\n",
			metric.Layer,
			metric.Duration,
			metric.Norm1Duration,
			metric.AttentionDuration,
			metric.Norm2Duration,
			metric.MLPDuration,
			metric.ScoreBeaverMultiplications,
			metric.ValueBeaverMultiplications,
			metric.OpenedMasks,
			metric.PublicLinearNodeSessions,
			metric.EstimatedOnlineBytes,
			metric.KVCacheKeys,
			metric.KVCacheValues)
	}
	fmt.Printf("decoded logits: %v\n", logits)
	fmt.Printf("plaintext logits: %v\n", plaintextLogits)
	fmt.Printf("max logit abs error: %.8f\n", maxLogitErr)
	fmt.Printf("max abs error limit: %.8f\n", maxAbsErrorLimit)
	return nil
}

func runDebugTransformerBlockOnMatrixShares(ctx context.Context, nodeURLs []string, sessionID string, modulus int64, inputShares [][][]uint64, wq [][]uint64, wk [][]uint64, wv [][]uint64, mlpW1 [][]uint64, mlpW2 [][]uint64, rms1Weight []float64, rms2Weight []float64, rmsEpsilon float64, fixedScaleBits uint) (debugTransformerBlockRun, error) {
	var out debugTransformerBlockRun
	if len(inputShares) != 2 || len(inputShares[0]) == 0 || len(inputShares[0][0]) == 0 {
		return out, errors.New("transformer input shares must be a non-empty two-party matrix")
	}
	blockStarted := time.Now()

	norm1Started := time.Now()
	norm1Shares, err := debugRMSNormMatrixShares(inputShares, rms1Weight, rmsEpsilon, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("norm1: %w", err)
	}
	out.Norm1Duration = time.Since(norm1Started)

	attentionStarted := time.Now()
	attentionOutputShares, attentionStats, err := runDebugAttentionOnMatrixShares(ctx, nodeURLs, sessionID+"-attn", modulus, norm1Shares, wq, wk, wv, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("attention: %w", err)
	}
	out.AttentionDuration = time.Since(attentionStarted)
	out.AttentionStats = attentionStats

	inputFlat := flattenUint64MatrixShares(inputShares)
	residual1Flat, err := addVectorSharePairs(inputFlat, attentionOutputShares)
	if err != nil {
		return out, fmt.Errorf("attention residual: %w", err)
	}
	rows := len(inputShares[0])
	cols := len(inputShares[0][0])
	residual1Shares, err := unflattenUint64MatrixShares(residual1Flat, rows, cols)
	if err != nil {
		return out, err
	}

	norm2Started := time.Now()
	norm2Shares, err := debugRMSNormMatrixShares(residual1Shares, rms2Weight, rmsEpsilon, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("norm2: %w", err)
	}
	out.Norm2Duration = time.Since(norm2Started)

	mlpStarted := time.Now()
	hiddenShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-mlp-w1", modulus, mlpW1, norm2Shares, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("mlp w1: %w", err)
	}
	activatedShares, err := debugCubicActivationMatrixShares(hiddenShares, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("mlp activation: %w", err)
	}
	projectedShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-mlp-w2", modulus, mlpW2, activatedShares, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("mlp w2: %w", err)
	}
	out.MLPDuration = time.Since(mlpStarted)

	mlpFlat := flattenUint64MatrixShares(projectedShares)
	finalFlat, err := addVectorSharePairs(residual1Flat, mlpFlat)
	if err != nil {
		return out, fmt.Errorf("mlp residual: %w", err)
	}
	finalShares, err := unflattenUint64MatrixShares(finalFlat, rows, cols)
	if err != nil {
		return out, err
	}
	out.OutputShares = finalShares
	out.PublicLinearNodeSessions = rows * 5
	out.TotalDuration = time.Since(blockStarted)
	return out, nil
}

func runDebugAttentionOnMatrixShares(ctx context.Context, nodeURLs []string, sessionID string, modulus int64, inputShares [][][]uint64, wq [][]uint64, wk [][]uint64, wv [][]uint64, fixedScaleBits uint) ([][]uint64, debugAttentionRunStats, error) {
	var stats debugAttentionRunStats
	if len(inputShares) != 2 || len(inputShares[0]) == 0 || len(inputShares[0][0]) == 0 {
		return nil, stats, errors.New("attention input shares must be a non-empty two-party matrix")
	}
	if len(inputShares[0]) != len(inputShares[1]) || len(inputShares[0][0]) != len(inputShares[1][0]) {
		return nil, stats, fmt.Errorf("attention input share shapes differ")
	}

	qShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-q", modulus, wq, inputShares, fixedScaleBits)
	if err != nil {
		return nil, stats, fmt.Errorf("q projection: %w", err)
	}
	kShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-k", modulus, wk, inputShares, fixedScaleBits)
	if err != nil {
		return nil, stats, fmt.Errorf("k projection: %w", err)
	}
	vShares, err := runPublicLinearMatrixOnNodes(ctx, nodeURLs, sessionID+"-v", modulus, wv, inputShares, fixedScaleBits)
	if err != nil {
		return nil, stats, fmt.Errorf("v projection: %w", err)
	}

	seqLen := len(inputShares[0])
	headDim := len(wq[0])
	valueDim := len(wv[0])
	qFlat := flattenUint64MatrixShares(qShares)
	kFlat := flattenUint64MatrixShares(kShares)
	scoreProductShares, scoreOpenedD, scoreOpenedE, err := runBeaverMatMulOnNodes(ctx, nodeURLs, sessionID+"-scores", modulus, qFlat, kFlat, seqLen, headDim, seqLen, true)
	if err != nil {
		return nil, stats, fmt.Errorf("QK^T: %w", err)
	}
	scoreShares, err := debugTruncateAndReshareOutputShares(scoreProductShares[0], scoreProductShares[1], fixedScaleBits)
	if err != nil {
		return nil, stats, fmt.Errorf("score truncate: %w", err)
	}
	scoreEncoded, err := reconstructUint64Shares(scoreShares[0], scoreShares[1])
	if err != nil {
		return nil, stats, err
	}
	scoreFloat := twopc.DecodeFixedVector(scoreEncoded, fixedScaleBits)
	scoreScale := math.Sqrt(float64(headDim))
	for i := range scoreFloat {
		scoreFloat[i] /= scoreScale
	}
	probs, err := twopc.DebugSoftmaxFloatPlain(scoreFloat, seqLen, seqLen)
	if err != nil {
		return nil, stats, fmt.Errorf("softmax: %w", err)
	}
	probEncoded, err := twopc.EncodeFixedVector(probs, fixedScaleBits)
	if err != nil {
		return nil, stats, fmt.Errorf("encode softmax: %w", err)
	}
	probShares, err := makeRingVectorSharePair(probEncoded)
	if err != nil {
		return nil, stats, err
	}

	vFlat := flattenUint64MatrixShares(vShares)
	valueProductShares, valueOpenedD, valueOpenedE, err := runBeaverMatMulOnNodes(ctx, nodeURLs, sessionID+"-values", modulus, probShares, vFlat, seqLen, seqLen, valueDim, false)
	if err != nil {
		return nil, stats, fmt.Errorf("PV: %w", err)
	}
	outputShares, err := debugTruncateAndReshareOutputShares(valueProductShares[0], valueProductShares[1], fixedScaleBits)
	if err != nil {
		return nil, stats, fmt.Errorf("output truncate: %w", err)
	}

	stats.ScoreBeaverMultiplications = len(scoreOpenedD)
	stats.ValueBeaverMultiplications = len(valueOpenedD)
	stats.OpenedScoreMasks = len(scoreOpenedD) + len(scoreOpenedE)
	stats.OpenedValueMasks = len(valueOpenedD) + len(valueOpenedE)
	return outputShares, stats, nil
}

func waitForManifests(ctx context.Context, routerURL string, queryTags tags.Tags, required int, wait time.Duration) ([]api.ComputeManifest, error) {
	if wait <= 0 {
		return queryManifests(ctx, routerURL, queryTags, required)
	}

	deadline := time.Now().Add(wait)
	var lastCount int
	var lastErr error
	for {
		manifests, err := queryManifests(ctx, routerURL, queryTags, required)
		if err == nil {
			lastCount = len(manifests)
			if len(manifests) >= required {
				return manifests, nil
			}
		} else {
			lastErr = err
		}

		if time.Now().After(deadline) {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, fmt.Errorf("router returned %d matching node(s), need at least %d", lastCount, required)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func selectTwoPartyNodeURLs(manifests []api.ComputeManifest, fallbackA, fallbackB string) ([]string, string, error) {
	if len(manifests) < 2 {
		return nil, "", fmt.Errorf("need at least two manifests, got %d", len(manifests))
	}

	endpointA := strings.TrimRight(manifests[0].TwoPartyEndpoint, "/")
	endpointB := strings.TrimRight(manifests[1].TwoPartyEndpoint, "/")
	if endpointA != "" && endpointB != "" {
		if endpointA == endpointB {
			return nil, "", fmt.Errorf("two manifests advertise the same two-party endpoint %q", endpointA)
		}
		return []string{endpointA, endpointB}, "manifest-bound", nil
	}

	fallbackA = strings.TrimRight(fallbackA, "/")
	fallbackB = strings.TrimRight(fallbackB, "/")
	if fallbackA != "" && fallbackB != "" {
		if endpointA != "" || endpointB != "" {
			return nil, "", errors.New("only one manifest includes a two-party endpoint; refusing to mix attested endpoint binding with fallback URLs")
		}
		if fallbackA == fallbackB {
			return nil, "", fmt.Errorf("fallback two-party endpoints must be distinct, got %q", fallbackA)
		}
		return []string{fallbackA, fallbackB}, "legacy flags", nil
	}

	return nil, "", errors.New("matching manifests do not include two-party endpoints; pass -node-a-url and -node-b-url only for legacy nodes")
}

func createSession(ctx context.Context, nodeURL, sessionID string, modulus int64, operation string, weights [][]uint64) (twoPCSessionResponse, error) {
	req := twoPCSessionRequest{
		SessionID: sessionID,
		Modulus:   modulus,
		Operation: operation,
		Weights:   weights,
	}
	resp, err := postJSON[twoPCSessionRequest, twoPCSessionResponse](ctx, nodeURL, "/_2pc/sessions", req)
	if err != nil && operation == "beaver_mul" && strings.Contains(err.Error(), "unsupported operation") {
		return resp, fmt.Errorf("%w; the selected remote-attested node endpoint does not support phase-4 beaver_mul yet (upgrade/rebuild the real node binary with the latest _2pc handler; do not fall back to fake attestation for this validation)", err)
	}
	return resp, err
}

func runPublicLinearOnNodes(ctx context.Context, nodeURLs []string, sessionID string, modulus int64, weights [][]uint64, vectorShares [][]uint64) ([]twoPCSessionResponse, error) {
	if len(nodeURLs) != len(vectorShares) {
		return nil, fmt.Errorf("node count %d does not match vector share count %d", len(nodeURLs), len(vectorShares))
	}
	outputs := make([]twoPCSessionResponse, 0, len(nodeURLs))
	for i, nodeURL := range nodeURLs {
		if _, err := createSession(ctx, nodeURL, sessionID, modulus, "public_linear", weights); err != nil {
			return nil, fmt.Errorf("party %d create session: %w", i+1, err)
		}
		if _, err := sendVectorInputShare(ctx, nodeURL, sessionID, vectorShares[i]); err != nil {
			return nil, fmt.Errorf("party %d send vector input share: %w", i+1, err)
		}
		if _, err := runSession(ctx, nodeURL, sessionID, "public_linear"); err != nil {
			return nil, fmt.Errorf("party %d run session: %w", i+1, err)
		}
		out, err := getOutputShare(ctx, nodeURL, sessionID)
		if err != nil {
			return nil, fmt.Errorf("party %d get output share: %w", i+1, err)
		}
		outputs = append(outputs, out)
	}
	if len(outputs) != 2 {
		return nil, fmt.Errorf("expected exactly two public_linear outputs, got %d", len(outputs))
	}
	if len(outputs[0].OutputVectorShare) == 0 || len(outputs[1].OutputVectorShare) == 0 {
		return nil, errors.New("node output vector share is missing")
	}
	if len(outputs[0].OutputVectorShare) != len(outputs[1].OutputVectorShare) {
		return nil, fmt.Errorf("output vector share lengths differ: %d vs %d", len(outputs[0].OutputVectorShare), len(outputs[1].OutputVectorShare))
	}
	return outputs, nil
}

func runPublicLinearMatrixOnNodes(ctx context.Context, nodeURLs []string, sessionIDPrefix string, modulus int64, weights [][]uint64, matrixShares [][][]uint64, fixedScaleBits uint) ([][][]uint64, error) {
	if err := validatePublicLinearMatrixShares(weights, matrixShares); err != nil {
		return nil, err
	}
	out, err := runPublicLinearMatrixBatchOnNodes(ctx, nodeURLs, sessionIDPrefix, modulus, weights, matrixShares, fixedScaleBits)
	if err == nil {
		return out, nil
	}
	if isUnsupportedPublicLinearMatrixError(err) {
		return runPublicLinearMatrixRowsOnNodes(ctx, nodeURLs, sessionIDPrefix+"-compat", modulus, weights, matrixShares, fixedScaleBits)
	}
	return nil, err
}

func validatePublicLinearMatrixShares(weights [][]uint64, matrixShares [][][]uint64) error {
	if len(matrixShares) != 2 {
		return fmt.Errorf("expected two matrix share parties, got %d", len(matrixShares))
	}
	if len(matrixShares[0]) != len(matrixShares[1]) {
		return fmt.Errorf("matrix share row counts differ: %d vs %d", len(matrixShares[0]), len(matrixShares[1]))
	}
	if len(matrixShares[0]) == 0 {
		return errors.New("matrix share must not be empty")
	}
	for row := range matrixShares[0] {
		if len(matrixShares[0][row]) != len(weights) {
			return fmt.Errorf("party 1 matrix row %d length %d does not match weight rows %d", row, len(matrixShares[0][row]), len(weights))
		}
		if len(matrixShares[1][row]) != len(weights) {
			return fmt.Errorf("party 2 matrix row %d length %d does not match weight rows %d", row, len(matrixShares[1][row]), len(weights))
		}
	}
	return nil
}

func runPublicLinearMatrixBatchOnNodes(ctx context.Context, nodeURLs []string, sessionID string, modulus int64, weights [][]uint64, matrixShares [][][]uint64, fixedScaleBits uint) ([][][]uint64, error) {
	outputs := make([]twoPCSessionResponse, 0, 2)
	for i, nodeURL := range nodeURLs {
		if _, err := createSession(ctx, nodeURL, sessionID, modulus, "public_linear_matrix", weights); err != nil {
			return nil, fmt.Errorf("party %d create matrix session: %w", i+1, err)
		}
		if _, err := sendMatrixInputShare(ctx, nodeURL, sessionID, matrixShares[i]); err != nil {
			return nil, fmt.Errorf("party %d send matrix input share: %w", i+1, err)
		}
		if _, err := runSession(ctx, nodeURL, sessionID, "public_linear_matrix"); err != nil {
			return nil, fmt.Errorf("party %d run matrix session: %w", i+1, err)
		}
		out, err := getOutputShare(ctx, nodeURL, sessionID)
		if err != nil {
			return nil, fmt.Errorf("party %d get matrix output share: %w", i+1, err)
		}
		outputs = append(outputs, out)
	}
	if len(outputs) != 2 {
		return nil, fmt.Errorf("expected exactly two public_linear_matrix outputs, got %d", len(outputs))
	}
	if len(outputs[0].OutputMatrixShare) != len(matrixShares[0]) || len(outputs[1].OutputMatrixShare) != len(matrixShares[1]) {
		return nil, fmt.Errorf("output matrix row counts differ from input: got %d/%d, want %d", len(outputs[0].OutputMatrixShare), len(outputs[1].OutputMatrixShare), len(matrixShares[0]))
	}

	out := [][][]uint64{
		make([][]uint64, len(matrixShares[0])),
		make([][]uint64, len(matrixShares[1])),
	}
	for row := range matrixShares[0] {
		if len(outputs[0].OutputMatrixShare[row]) != len(outputs[1].OutputMatrixShare[row]) {
			return nil, fmt.Errorf("output matrix row %d lengths differ: %d vs %d", row, len(outputs[0].OutputMatrixShare[row]), len(outputs[1].OutputMatrixShare[row]))
		}
		truncated, err := debugTruncateAndReshareOutputShares(outputs[0].OutputMatrixShare[row], outputs[1].OutputMatrixShare[row], fixedScaleBits)
		if err != nil {
			return nil, fmt.Errorf("row %d truncate: %w", row, err)
		}
		out[0][row] = truncated[0]
		out[1][row] = truncated[1]
	}
	return out, nil
}

func runPublicLinearMatrixRowsOnNodes(ctx context.Context, nodeURLs []string, sessionIDPrefix string, modulus int64, weights [][]uint64, matrixShares [][][]uint64, fixedScaleBits uint) ([][][]uint64, error) {
	out := [][][]uint64{
		make([][]uint64, len(matrixShares[0])),
		make([][]uint64, len(matrixShares[1])),
	}
	for row := range matrixShares[0] {
		outputs, err := runPublicLinearOnNodes(ctx, nodeURLs, fmt.Sprintf("%s-row-%d", sessionIDPrefix, row), modulus, weights, [][]uint64{matrixShares[0][row], matrixShares[1][row]})
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", row, err)
		}
		truncated, err := debugTruncateAndReshareOutputShares(outputs[0].OutputVectorShare, outputs[1].OutputVectorShare, fixedScaleBits)
		if err != nil {
			return nil, fmt.Errorf("row %d truncate: %w", row, err)
		}
		out[0][row] = truncated[0]
		out[1][row] = truncated[1]
	}
	return out, nil
}

func isUnsupportedPublicLinearMatrixError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, `unsupported two-party operation "public_linear_matrix"`) ||
		strings.Contains(msg, "unsupported two-party operation 'public_linear_matrix'")
}

func runBeaverMatMulOnNodes(ctx context.Context, nodeURLs []string, sessionID string, modulus int64, xShares [][]uint64, yShares [][]uint64, xRows, inner, yCols int, transposeY bool) ([][]uint64, []uint64, []uint64, error) {
	if len(xShares) != 2 || len(yShares) != 2 {
		return nil, nil, nil, fmt.Errorf("expected two parties for x/y shares")
	}
	xWant := xRows * inner
	if len(xShares[0]) != xWant || len(xShares[1]) != xWant {
		return nil, nil, nil, fmt.Errorf("x share lengths %d/%d do not match shape %dx%d", len(xShares[0]), len(xShares[1]), xRows, inner)
	}
	yWant := inner * yCols
	if transposeY {
		yWant = yCols * inner
	}
	if len(yShares[0]) != yWant || len(yShares[1]) != yWant {
		return nil, nil, nil, fmt.Errorf("y share lengths %d/%d do not match expected length %d", len(yShares[0]), len(yShares[1]), yWant)
	}

	leftTerms := [][]uint64{make([]uint64, 0, xRows*inner*yCols), make([]uint64, 0, xRows*inner*yCols)}
	rightTerms := [][]uint64{make([]uint64, 0, xRows*inner*yCols), make([]uint64, 0, xRows*inner*yCols)}
	for row := 0; row < xRows; row++ {
		for col := 0; col < yCols; col++ {
			for k := 0; k < inner; k++ {
				xIdx := row*inner + k
				yIdx := k*yCols + col
				if transposeY {
					yIdx = col*inner + k
				}
				for party := 0; party < 2; party++ {
					leftTerms[party] = append(leftTerms[party], xShares[party][xIdx])
					rightTerms[party] = append(rightTerms[party], yShares[party][yIdx])
				}
			}
		}
	}

	productShares, openedD, openedE, err := runBeaverMulOnNodesWithShares(ctx, nodeURLs, sessionID, modulus, leftTerms, rightTerms)
	if err != nil {
		return nil, nil, nil, err
	}

	out := [][]uint64{
		make([]uint64, xRows*yCols),
		make([]uint64, xRows*yCols),
	}
	for party := 0; party < 2; party++ {
		for row := 0; row < xRows; row++ {
			for col := 0; col < yCols; col++ {
				var sum uint64
				for k := 0; k < inner; k++ {
					idx := ((row*yCols)+col)*inner + k
					sum += productShares[party][idx]
				}
				out[party][row*yCols+col] = sum
			}
		}
	}
	return out, openedD, openedE, nil
}

func runBeaverMulOnNodesWithShares(ctx context.Context, nodeURLs []string, sessionID string, modulus int64, leftShares [][]uint64, rightShares [][]uint64) ([][]uint64, []uint64, []uint64, error) {
	if len(leftShares) != 2 || len(rightShares) != 2 {
		return nil, nil, nil, fmt.Errorf("expected two parties for beaver inputs")
	}
	if len(leftShares[0]) != len(leftShares[1]) || len(rightShares[0]) != len(rightShares[1]) || len(leftShares[0]) != len(rightShares[0]) {
		return nil, nil, nil, fmt.Errorf("beaver input share lengths differ: left %d/%d right %d/%d", len(leftShares[0]), len(leftShares[1]), len(rightShares[0]), len(rightShares[1]))
	}
	tripleA, tripleB, tripleC, err := makeBeaverTripleVectorShares(len(leftShares[0]))
	if err != nil {
		return nil, nil, nil, err
	}

	maskOutputs := make([]twoPCSessionResponse, 0, 2)
	for i, nodeURL := range nodeURLs {
		if _, err := createSession(ctx, nodeURL, sessionID, modulus, "beaver_mul", nil); err != nil {
			return nil, nil, nil, fmt.Errorf("party %d create session: %w", i+1, err)
		}
		if _, err := sendBeaverInputShare(ctx, nodeURL, sessionID, leftShares[i], rightShares[i], tripleA[i], tripleB[i], tripleC[i], i == 0); err != nil {
			return nil, nil, nil, fmt.Errorf("party %d send beaver input share: %w", i+1, err)
		}
		out, err := runSession(ctx, nodeURL, sessionID, "beaver_mul")
		if err != nil {
			return nil, nil, nil, fmt.Errorf("party %d run mask round: %w", i+1, err)
		}
		maskOutputs = append(maskOutputs, out)
	}
	count := len(leftShares[0])
	if len(maskOutputs[0].MaskDShare) != count || len(maskOutputs[1].MaskDShare) != count {
		return nil, nil, nil, errors.New("node mask d share is missing or wrong length")
	}
	if len(maskOutputs[0].MaskEShare) != count || len(maskOutputs[1].MaskEShare) != count {
		return nil, nil, nil, errors.New("node mask e share is missing or wrong length")
	}

	openedD := make([]uint64, count)
	openedE := make([]uint64, count)
	for i := 0; i < count; i++ {
		openedD[i] = maskOutputs[0].MaskDShare[i] + maskOutputs[1].MaskDShare[i]
		openedE[i] = maskOutputs[0].MaskEShare[i] + maskOutputs[1].MaskEShare[i]
	}

	outputs := make([]twoPCSessionResponse, 0, 2)
	for i, nodeURL := range nodeURLs {
		if _, err := sendBeaverOpening(ctx, nodeURL, sessionID, openedD, openedE); err != nil {
			return nil, nil, nil, fmt.Errorf("party %d send beaver opening: %w", i+1, err)
		}
		if _, err := runSession(ctx, nodeURL, sessionID, "beaver_mul"); err != nil {
			return nil, nil, nil, fmt.Errorf("party %d run multiply round: %w", i+1, err)
		}
		out, err := getOutputShare(ctx, nodeURL, sessionID)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("party %d get output share: %w", i+1, err)
		}
		outputs = append(outputs, out)
	}
	if len(outputs[0].OutputVectorShare) != count || len(outputs[1].OutputVectorShare) != count {
		return nil, nil, nil, errors.New("node output vector share is missing or wrong length")
	}
	return [][]uint64{outputs[0].OutputVectorShare, outputs[1].OutputVectorShare}, openedD, openedE, nil
}

func sendScalarInputShare(ctx context.Context, nodeURL, sessionID string, share int64) (twoPCSessionResponse, error) {
	return postJSON[twoPCInputShareRequest, twoPCSessionResponse](ctx, nodeURL, "/_2pc/sessions/"+sessionID+"/input-share", twoPCInputShareRequest{Share: share})
}

func sendVectorInputShare(ctx context.Context, nodeURL, sessionID string, share []uint64) (twoPCSessionResponse, error) {
	return postJSON[twoPCInputShareRequest, twoPCSessionResponse](ctx, nodeURL, "/_2pc/sessions/"+sessionID+"/input-share", twoPCInputShareRequest{VectorShare: share})
}

func sendMatrixInputShare(ctx context.Context, nodeURL, sessionID string, share [][]uint64) (twoPCSessionResponse, error) {
	return postJSON[twoPCInputShareRequest, twoPCSessionResponse](ctx, nodeURL, "/_2pc/sessions/"+sessionID+"/input-share", twoPCInputShareRequest{MatrixShare: share})
}

func sendBeaverInputShare(ctx context.Context, nodeURL, sessionID string, xShare, yShare, tripleAShare, tripleBShare, tripleCShare []uint64, addPublicTerm bool) (twoPCSessionResponse, error) {
	return postJSON[twoPCInputShareRequest, twoPCSessionResponse](ctx, nodeURL, "/_2pc/sessions/"+sessionID+"/input-share", twoPCInputShareRequest{
		XShare:        xShare,
		YShare:        yShare,
		TripleAShare:  tripleAShare,
		TripleBShare:  tripleBShare,
		TripleCShare:  tripleCShare,
		AddPublicTerm: &addPublicTerm,
	})
}

func sendBeaverOpening(ctx context.Context, nodeURL, sessionID string, openedD, openedE []uint64) (twoPCSessionResponse, error) {
	return postJSON[twoPCInputShareRequest, twoPCSessionResponse](ctx, nodeURL, "/_2pc/sessions/"+sessionID+"/input-share", twoPCInputShareRequest{
		OpenedD: openedD,
		OpenedE: openedE,
	})
}

func runSession(ctx context.Context, nodeURL, sessionID string, operation string) (twoPCSessionResponse, error) {
	return postJSON[map[string]string, twoPCSessionResponse](ctx, nodeURL, "/_2pc/sessions/"+sessionID+"/run", map[string]string{"operation": operation})
}

func getOutputShare(ctx context.Context, nodeURL, sessionID string) (twoPCSessionResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(nodeURL, "/")+"/_2pc/sessions/"+sessionID+"/output-share", nil)
	if err != nil {
		return twoPCSessionResponse{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return twoPCSessionResponse{}, err
	}
	defer resp.Body.Close()
	return decodeNodeResponse[twoPCSessionResponse](resp)
}

func postJSON[In any, Out any](ctx context.Context, baseURL, path string, in In) (Out, error) {
	var zero Out
	body, err := json.Marshal(in)
	if err != nil {
		return zero, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return zero, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return zero, err
	}
	defer resp.Body.Close()
	return decodeNodeResponse[Out](resp)
}

func decodeNodeResponse[Out any](resp *http.Response) (Out, error) {
	var out Out
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return out, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("node returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, err
	}
	return out, nil
}

func makeShares(secretValue, modulus int64) (int64, int64, error) {
	shareA, err := rand.Int(rand.Reader, big.NewInt(modulus))
	if err != nil {
		return 0, 0, fmt.Errorf("failed to generate share: %w", err)
	}
	a := shareA.Int64()
	b := mod(secretValue-a, modulus)
	return a, b, nil
}

func makeRingVectorShares(values []uint64) ([]uint64, []uint64, error) {
	a := make([]uint64, len(values))
	b := make([]uint64, len(values))
	for i, value := range values {
		shareA, err := randUint64()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to generate vector share %d: %w", i, err)
		}
		a[i] = shareA
		b[i] = value - shareA
	}
	return a, b, nil
}

func makeRingVectorSharePair(values []uint64) ([][]uint64, error) {
	a, b, err := makeRingVectorShares(values)
	if err != nil {
		return nil, err
	}
	return [][]uint64{a, b}, nil
}

func makeRingMatrixShares(values [][]uint64) ([][][]uint64, error) {
	out := [][][]uint64{
		make([][]uint64, len(values)),
		make([][]uint64, len(values)),
	}
	for row := range values {
		a, b, err := makeRingVectorShares(values[row])
		if err != nil {
			return nil, fmt.Errorf("share matrix row %d: %w", row, err)
		}
		out[0][row] = a
		out[1][row] = b
	}
	return out, nil
}

func debugRMSNormMatrixShares(matrixShares [][][]uint64, weight []float64, epsilon float64, fixedScaleBits uint) ([][][]uint64, error) {
	encoded, err := reconstructMatrixShares(matrixShares)
	if err != nil {
		return nil, err
	}
	decoded := make([][]float64, len(encoded))
	for row := range encoded {
		decoded[row] = twopc.DecodeFixedVector(encoded[row], fixedScaleBits)
	}
	normalized, err := twopc.DebugRMSNormFloatPlain(decoded, weight, epsilon)
	if err != nil {
		return nil, err
	}
	normalizedEncoded, err := encodeFixedMatrix(normalized, fixedScaleBits)
	if err != nil {
		return nil, err
	}
	return makeRingMatrixShares(normalizedEncoded)
}

func debugCubicActivationMatrixShares(matrixShares [][][]uint64, fixedScaleBits uint) ([][][]uint64, error) {
	flat := flattenUint64MatrixShares(matrixShares)
	encoded, err := reconstructUint64Shares(flat[0], flat[1])
	if err != nil {
		return nil, err
	}
	activated, err := twopc.DebugCubicActivationPlain(encoded, fixedScaleBits)
	if err != nil {
		return nil, err
	}
	activatedShares, err := makeRingVectorSharePair(activated)
	if err != nil {
		return nil, err
	}
	rows := len(matrixShares[0])
	cols := len(matrixShares[0][0])
	return unflattenUint64MatrixShares(activatedShares, rows, cols)
}

func debugTruncateAndReshareOutputShares(a, b []uint64, shiftBits uint) ([][]uint64, error) {
	truncated, err := debugTruncateOutputShares(a, b, shiftBits)
	if err != nil {
		return nil, err
	}
	return makeRingVectorSharePair(sharesToUint64s(truncated))
}

func reconstructUint64Shares(a, b []uint64) ([]uint64, error) {
	if len(a) != len(b) {
		return nil, fmt.Errorf("share lengths differ: %d vs %d", len(a), len(b))
	}
	out := make([]uint64, len(a))
	for i := range out {
		out[i] = a[i] + b[i]
	}
	return out, nil
}

func reconstructMatrixShares(matrixShares [][][]uint64) ([][]uint64, error) {
	if len(matrixShares) != 2 {
		return nil, fmt.Errorf("expected two matrix share parties, got %d", len(matrixShares))
	}
	if len(matrixShares[0]) == 0 || len(matrixShares[0][0]) == 0 {
		return nil, errors.New("matrix shares must not be empty")
	}
	rows := len(matrixShares[0])
	cols := len(matrixShares[0][0])
	if len(matrixShares[1]) != rows {
		return nil, fmt.Errorf("matrix share row counts differ: %d vs %d", rows, len(matrixShares[1]))
	}
	out := make([][]uint64, rows)
	for row := 0; row < rows; row++ {
		if len(matrixShares[0][row]) != cols || len(matrixShares[1][row]) != cols {
			return nil, fmt.Errorf("matrix share row %d widths differ or are ragged", row)
		}
		out[row] = make([]uint64, cols)
		for col := 0; col < cols; col++ {
			out[row][col] = matrixShares[0][row][col] + matrixShares[1][row][col]
		}
	}
	return out, nil
}

func flattenUint64MatrixShares(values [][][]uint64) [][]uint64 {
	out := [][]uint64{
		make([]uint64, 0),
		make([]uint64, 0),
	}
	for party := 0; party < len(values) && party < 2; party++ {
		size := 0
		for row := range values[party] {
			size += len(values[party][row])
		}
		out[party] = make([]uint64, 0, size)
		for row := range values[party] {
			out[party] = append(out[party], values[party][row]...)
		}
	}
	return out
}

func unflattenUint64MatrixShares(flat [][]uint64, rows, cols int) ([][][]uint64, error) {
	if len(flat) != 2 {
		return nil, fmt.Errorf("expected two flat share parties, got %d", len(flat))
	}
	if rows <= 0 || cols <= 0 {
		return nil, fmt.Errorf("matrix dimensions must be positive, got %dx%d", rows, cols)
	}
	want := rows * cols
	if len(flat[0]) != want || len(flat[1]) != want {
		return nil, fmt.Errorf("flat share lengths %d/%d do not match shape %dx%d", len(flat[0]), len(flat[1]), rows, cols)
	}
	out := [][][]uint64{
		make([][]uint64, rows),
		make([][]uint64, rows),
	}
	for party := 0; party < 2; party++ {
		for row := 0; row < rows; row++ {
			out[party][row] = make([]uint64, cols)
			copy(out[party][row], flat[party][row*cols:(row+1)*cols])
		}
	}
	return out, nil
}

func addVectorSharePairs(a, b [][]uint64) ([][]uint64, error) {
	if len(a) != 2 || len(b) != 2 {
		return nil, fmt.Errorf("expected two share parties for both addends")
	}
	if len(a[0]) != len(a[1]) || len(b[0]) != len(b[1]) || len(a[0]) != len(b[0]) {
		return nil, fmt.Errorf("share lengths differ: left %d/%d right %d/%d", len(a[0]), len(a[1]), len(b[0]), len(b[1]))
	}
	out := [][]uint64{
		make([]uint64, len(a[0])),
		make([]uint64, len(a[0])),
	}
	for party := 0; party < 2; party++ {
		for i := range out[party] {
			out[party][i] = a[party][i] + b[party][i]
		}
	}
	return out, nil
}

func flattenFloatMatrix(values [][]float64) []float64 {
	size := 0
	for row := range values {
		size += len(values[row])
	}
	out := make([]float64, 0, size)
	for row := range values {
		out = append(out, values[row]...)
	}
	return out
}

func randUint64() (uint64, error) {
	max := new(big.Int).Lsh(big.NewInt(1), 64)
	value, err := rand.Int(rand.Reader, max)
	if err != nil {
		return 0, err
	}
	return value.Uint64(), nil
}

func makeBeaverTripleVectorShares(count int) ([][]uint64, [][]uint64, [][]uint64, error) {
	if count <= 0 {
		return nil, nil, nil, errors.New("beaver triple count must be positive")
	}
	aPlain := make([]uint64, count)
	bPlain := make([]uint64, count)
	cPlain := make([]uint64, count)
	for i := 0; i < count; i++ {
		a, err := randUint64()
		if err != nil {
			return nil, nil, nil, fmt.Errorf("generate beaver a[%d]: %w", i, err)
		}
		b, err := randUint64()
		if err != nil {
			return nil, nil, nil, fmt.Errorf("generate beaver b[%d]: %w", i, err)
		}
		aPlain[i] = a
		bPlain[i] = b
		cPlain[i] = a * b
	}

	a0, a1, err := makeRingVectorShares(aPlain)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("share beaver a: %w", err)
	}
	b0, b1, err := makeRingVectorShares(bPlain)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("share beaver b: %w", err)
	}
	c0, c1, err := makeRingVectorShares(cPlain)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("share beaver c: %w", err)
	}
	return [][]uint64{a0, a1}, [][]uint64{b0, b1}, [][]uint64{c0, c1}, nil
}

func parseUint64CSV(raw string) ([]uint64, error) {
	parts := strings.Split(raw, ",")
	out := make([]uint64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("invalid uint64 vector %q", raw)
		}
		value, ok := new(big.Int).SetString(part, 10)
		if !ok || value.Sign() < 0 || value.BitLen() > 64 {
			return nil, fmt.Errorf("invalid uint64 value %q", part)
		}
		out = append(out, value.Uint64())
	}
	if len(out) == 0 {
		return nil, errors.New("vector must not be empty")
	}
	return out, nil
}

func parseWeightsJSON(raw string) ([][]uint64, error) {
	var weights [][]uint64
	if err := json.Unmarshal([]byte(raw), &weights); err != nil {
		return nil, fmt.Errorf("invalid weights JSON: %w", err)
	}
	if len(weights) == 0 {
		return nil, errors.New("weights must not be empty")
	}
	outLen := len(weights[0])
	if outLen == 0 {
		return nil, errors.New("weights must have at least one output column")
	}
	for row := range weights {
		if len(weights[row]) != outLen {
			return nil, fmt.Errorf("weight row %d has length %d, want %d", row, len(weights[row]), outLen)
		}
	}
	return weights, nil
}

func parsePublicLinearInputs(vectorCSV string, weightsJSON string, fixedScaleBits uint) ([]uint64, [][]uint64, []float64, [][]float64, error) {
	if fixedScaleBits == 0 {
		vector, err := parseUint64CSV(vectorCSV)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		weights, err := parseWeightsJSON(weightsJSON)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		return vector, weights, nil, nil, nil
	}

	floatVector, err := parseFloatCSV(vectorCSV)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	floatWeights, err := parseFloatWeightsJSON(weightsJSON)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	vector, err := twopc.EncodeFixedVector(floatVector, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	weights := make([][]uint64, len(floatWeights))
	for row := range floatWeights {
		encoded, err := twopc.EncodeFixedVector(floatWeights[row], fixedScaleBits)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("encode fixed weights row %d: %w", row, err)
		}
		weights[row] = encoded
	}
	return vector, weights, floatVector, floatWeights, nil
}

func parseDebugMLPInputs(vectorCSV string, w1JSON string, w2JSON string, fixedScaleBits uint) ([]uint64, [][]uint64, [][]uint64, []float64, [][]float64, [][]float64, error) {
	if fixedScaleBits == 0 {
		return nil, nil, nil, nil, nil, nil, errors.New("debug_mlp requires fixed-scale-bits greater than zero")
	}
	floatVector, err := parseFloatCSV(vectorCSV)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}
	floatW1, err := parseFloatWeightsJSON(w1JSON)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("mlp-w1: %w", err)
	}
	floatW2, err := parseFloatWeightsJSON(w2JSON)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("mlp-w2: %w", err)
	}
	if len(floatVector) != len(floatW1) {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("vector length %d does not match mlp-w1 rows %d", len(floatVector), len(floatW1))
	}
	hidden := len(floatW1[0])
	if len(floatW2) != hidden {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("mlp-w2 rows %d do not match hidden width %d", len(floatW2), hidden)
	}
	if len(floatW2[0]) != len(floatVector) {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("mlp-w2 output columns %d do not match residual length %d", len(floatW2[0]), len(floatVector))
	}

	vector, err := twopc.EncodeFixedVector(floatVector, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}
	w1, err := encodeFixedMatrix(floatW1, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("encode mlp-w1: %w", err)
	}
	w2, err := encodeFixedMatrix(floatW2, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("encode mlp-w2: %w", err)
	}
	return vector, w1, w2, floatVector, floatW1, floatW2, nil
}

func parseDebugAttentionInputs(xJSON string, wqJSON string, wkJSON string, wvJSON string, fixedScaleBits uint) ([][]uint64, [][]uint64, [][]uint64, [][]uint64, [][]float64, [][]float64, [][]float64, [][]float64, error) {
	if fixedScaleBits == 0 {
		return nil, nil, nil, nil, nil, nil, nil, nil, errors.New("debug_attention requires fixed-scale-bits greater than zero")
	}

	floatX, floatWq, floatWk, floatWv, err := parseDebugAttentionFloatInputs(xJSON, wqJSON, wkJSON, wvJSON)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	x, err := encodeFixedMatrix(floatX, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode attention-x: %w", err)
	}
	wq, err := encodeFixedMatrix(floatWq, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode attention-wq: %w", err)
	}
	wk, err := encodeFixedMatrix(floatWk, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode attention-wk: %w", err)
	}
	wv, err := encodeFixedMatrix(floatWv, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode attention-wv: %w", err)
	}
	return x, wq, wk, wv, floatX, floatWq, floatWk, floatWv, nil
}

func parseDebugTransformerInputs(xJSON string, wqJSON string, wkJSON string, wvJSON string, mlpW1JSON string, mlpW2JSON string, rms1JSON string, rms2JSON string, fixedScaleBits uint) ([][]uint64, [][]uint64, [][]uint64, [][]uint64, [][]uint64, [][]uint64, [][]float64, [][]float64, [][]float64, [][]float64, [][]float64, [][]float64, []float64, []float64, error) {
	if fixedScaleBits == 0 {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, errors.New("debug_transformer requires fixed-scale-bits greater than zero")
	}

	floatX, floatWq, floatWk, floatWv, floatMLPW1, floatMLPW2, rms1Weight, rms2Weight, err := parseDebugTransformerFloatInputs(xJSON, wqJSON, wkJSON, wvJSON, mlpW1JSON, mlpW2JSON, rms1JSON, rms2JSON)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	x, err := encodeFixedMatrix(floatX, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode transformer-x: %w", err)
	}
	wq, err := encodeFixedMatrix(floatWq, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode transformer-wq: %w", err)
	}
	wk, err := encodeFixedMatrix(floatWk, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode transformer-wk: %w", err)
	}
	wv, err := encodeFixedMatrix(floatWv, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode transformer-wv: %w", err)
	}
	mlpW1, err := encodeFixedMatrix(floatMLPW1, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode transformer-mlp-w1: %w", err)
	}
	mlpW2, err := encodeFixedMatrix(floatMLPW2, fixedScaleBits)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("encode transformer-mlp-w2: %w", err)
	}
	return x, wq, wk, wv, mlpW1, mlpW2, floatX, floatWq, floatWk, floatWv, floatMLPW1, floatMLPW2, rms1Weight, rms2Weight, nil
}

func parseDebugTokenGenerationInputs(prompt string, vocabRaw string, generateSteps int, embeddingJSON string, wqJSON string, wkJSON string, wvJSON string, mlpW1JSON string, mlpW2JSON string, rms1JSON string, rms2JSON string, lmHeadJSON string, fixedScaleBits uint) (debugTokenGenerationInputs, error) {
	var out debugTokenGenerationInputs
	if fixedScaleBits == 0 {
		return out, errors.New("debug_token_gen requires fixed-scale-bits greater than zero")
	}
	if generateSteps < 2 || generateSteps > 8 {
		return out, fmt.Errorf("generate-tokens must be between 2 and 8 for phase 7, got %d", generateSteps)
	}
	vocab, err := parseTokenVocab(vocabRaw)
	if err != nil {
		return out, err
	}
	promptTokenIDs, err := tokenizePrompt(prompt, vocab)
	if err != nil {
		return out, err
	}

	embedding := defaultTokenEmbedding(len(vocab), 4)
	if strings.TrimSpace(embeddingJSON) != "" {
		embedding, err = parseFloatWeightsJSON(embeddingJSON)
		if err != nil {
			return out, fmt.Errorf("token-embedding: %w", err)
		}
	}
	if len(embedding) != len(vocab) {
		return out, fmt.Errorf("token-embedding rows %d do not match vocab size %d", len(embedding), len(vocab))
	}
	hidden := len(embedding[0])

	floatWq := defaultAttentionProjectionWeights(hidden, 0.25, 0.03125)
	floatWk := defaultAttentionProjectionWeights(hidden, 0.1875, -0.015625)
	floatWv := defaultAttentionProjectionWeights(hidden, 0.5, 0.0625)
	floatMLPW1, floatMLPW2 := defaultTransformerMLPWeights(hidden, hidden*2)
	rms1Weight := onesFloatVector(hidden)
	rms2Weight := onesFloatVector(hidden)
	floatLMHead := defaultTokenLMHead(hidden, len(vocab))
	if strings.TrimSpace(wqJSON) != "" {
		floatWq, err = parseFloatWeightsJSON(wqJSON)
		if err != nil {
			return out, fmt.Errorf("token transformer-wq: %w", err)
		}
	}
	if strings.TrimSpace(wkJSON) != "" {
		floatWk, err = parseFloatWeightsJSON(wkJSON)
		if err != nil {
			return out, fmt.Errorf("token transformer-wk: %w", err)
		}
	}
	if strings.TrimSpace(wvJSON) != "" {
		floatWv, err = parseFloatWeightsJSON(wvJSON)
		if err != nil {
			return out, fmt.Errorf("token transformer-wv: %w", err)
		}
	}
	if strings.TrimSpace(mlpW1JSON) != "" {
		floatMLPW1, err = parseFloatWeightsJSON(mlpW1JSON)
		if err != nil {
			return out, fmt.Errorf("token transformer-mlp-w1: %w", err)
		}
	}
	if strings.TrimSpace(mlpW2JSON) != "" {
		floatMLPW2, err = parseFloatWeightsJSON(mlpW2JSON)
		if err != nil {
			return out, fmt.Errorf("token transformer-mlp-w2: %w", err)
		}
	}
	if strings.TrimSpace(rms1JSON) != "" {
		rms1Weight, err = parseFloatVectorInput(rms1JSON)
		if err != nil {
			return out, fmt.Errorf("token transformer-rms1-weight: %w", err)
		}
	}
	if strings.TrimSpace(rms2JSON) != "" {
		rms2Weight, err = parseFloatVectorInput(rms2JSON)
		if err != nil {
			return out, fmt.Errorf("token transformer-rms2-weight: %w", err)
		}
	}
	if strings.TrimSpace(lmHeadJSON) != "" {
		floatLMHead, err = parseFloatWeightsJSON(lmHeadJSON)
		if err != nil {
			return out, fmt.Errorf("token-lm-head: %w", err)
		}
	}
	if err := validateDebugTokenGenerationShapes(embedding, floatWq, floatWk, floatWv, floatMLPW1, floatMLPW2, floatLMHead, rms1Weight, rms2Weight, len(vocab)); err != nil {
		return out, err
	}

	encodedEmbedding, err := encodeFixedMatrix(embedding, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode token-embedding: %w", err)
	}
	wq, err := encodeFixedMatrix(floatWq, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode token-wq: %w", err)
	}
	wk, err := encodeFixedMatrix(floatWk, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode token-wk: %w", err)
	}
	wv, err := encodeFixedMatrix(floatWv, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode token-wv: %w", err)
	}
	mlpW1, err := encodeFixedMatrix(floatMLPW1, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode token-mlp-w1: %w", err)
	}
	mlpW2, err := encodeFixedMatrix(floatMLPW2, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode token-mlp-w2: %w", err)
	}
	lmHead, err := encodeFixedMatrix(floatLMHead, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode token-lm-head: %w", err)
	}

	out = debugTokenGenerationInputs{
		PromptTokenIDs: promptTokenIDs,
		Vocab:          vocab,
		Embedding:      encodedEmbedding,
		Wq:             wq,
		Wk:             wk,
		Wv:             wv,
		MLPW1:          mlpW1,
		MLPW2:          mlpW2,
		LMHead:         lmHead,
		FloatEmbedding: embedding,
		FloatWq:        floatWq,
		FloatWk:        floatWk,
		FloatWv:        floatWv,
		FloatMLPW1:     floatMLPW1,
		FloatMLPW2:     floatMLPW2,
		FloatLMHead:    floatLMHead,
		RMS1Weight:     rms1Weight,
		RMS2Weight:     rms2Weight,
	}
	return out, nil
}

func parseDebugSmallModelInputs(configPath string, profile string, prompt string, vocabRaw string, layerCount int, rmsEpsilon float64, fixedScaleBits uint) (debugSmallModelInputs, error) {
	var out debugSmallModelInputs
	if fixedScaleBits == 0 {
		return out, errors.New("debug_small_model requires fixed-scale-bits greater than zero")
	}
	cfg, err := loadDebugSmallModelConfig(configPath, profile, prompt, vocabRaw, layerCount, rmsEpsilon)
	if err != nil {
		return out, err
	}
	if cfg.RMSEpsilon != nil {
		rmsEpsilon = *cfg.RMSEpsilon
	}
	if err := validateDebugSmallModelConfig(cfg); err != nil {
		return out, err
	}
	promptTokenIDs, err := tokenizePrompt(cfg.Prompt, cfg.Vocab)
	if err != nil {
		return out, err
	}
	encodedEmbedding, err := encodeFixedMatrix(cfg.Embedding, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode small model embedding: %w", err)
	}
	encodedLMHead, err := encodeFixedMatrix(cfg.LMHead, fixedScaleBits)
	if err != nil {
		return out, fmt.Errorf("encode small model lm_head: %w", err)
	}
	layers := make([]debugSmallModelLayerInputs, len(cfg.Layers))
	for i, layer := range cfg.Layers {
		wq, err := encodeFixedMatrix(layer.Wq, fixedScaleBits)
		if err != nil {
			return out, fmt.Errorf("encode layer %d wq: %w", i, err)
		}
		wk, err := encodeFixedMatrix(layer.Wk, fixedScaleBits)
		if err != nil {
			return out, fmt.Errorf("encode layer %d wk: %w", i, err)
		}
		wv, err := encodeFixedMatrix(layer.Wv, fixedScaleBits)
		if err != nil {
			return out, fmt.Errorf("encode layer %d wv: %w", i, err)
		}
		mlpW1, err := encodeFixedMatrix(layer.MLPW1, fixedScaleBits)
		if err != nil {
			return out, fmt.Errorf("encode layer %d mlp_w1: %w", i, err)
		}
		mlpW2, err := encodeFixedMatrix(layer.MLPW2, fixedScaleBits)
		if err != nil {
			return out, fmt.Errorf("encode layer %d mlp_w2: %w", i, err)
		}
		layers[i] = debugSmallModelLayerInputs{
			Wq:         wq,
			Wk:         wk,
			Wv:         wv,
			MLPW1:      mlpW1,
			MLPW2:      mlpW2,
			FloatWq:    layer.Wq,
			FloatWk:    layer.Wk,
			FloatWv:    layer.Wv,
			FloatMLPW1: layer.MLPW1,
			FloatMLPW2: layer.MLPW2,
			RMS1Weight: layer.RMS1Weight,
			RMS2Weight: layer.RMS2Weight,
		}
	}
	out = debugSmallModelInputs{
		ModelName:      cfg.ModelName,
		PromptTokenIDs: promptTokenIDs,
		Vocab:          cfg.Vocab,
		Embedding:      encodedEmbedding,
		LMHead:         encodedLMHead,
		Layers:         layers,
		FloatEmbedding: cfg.Embedding,
		FloatLMHead:    cfg.LMHead,
		RMSEpsilon:     rmsEpsilon,
	}
	return out, nil
}

func loadDebugSmallModelConfig(configPath string, profile string, prompt string, vocabRaw string, layerCount int, rmsEpsilon float64) (debugSmallModelConfig, error) {
	if strings.TrimSpace(configPath) == "" {
		return defaultDebugSmallModelConfig(profile, prompt, vocabRaw, layerCount, rmsEpsilon)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return debugSmallModelConfig{}, fmt.Errorf("read small-model-config: %w", err)
	}
	var cfg debugSmallModelConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return debugSmallModelConfig{}, fmt.Errorf("parse small-model-config JSON: %w", err)
	}
	if cfg.ModelName == "" {
		cfg.ModelName = "external-small-model"
	}
	if cfg.Prompt == "" {
		cfg.Prompt = prompt
	}
	if len(cfg.Vocab) == 0 {
		vocab, err := parseTokenVocab(vocabRaw)
		if err != nil {
			return debugSmallModelConfig{}, err
		}
		cfg.Vocab = vocab
	}
	if cfg.RMSEpsilon == nil {
		cfg.RMSEpsilon = &rmsEpsilon
	}
	return cfg, nil
}

func defaultDebugSmallModelConfig(profile string, prompt string, vocabRaw string, layerCount int, rmsEpsilon float64) (debugSmallModelConfig, error) {
	if layerCount <= 0 || layerCount > 8 {
		return debugSmallModelConfig{}, fmt.Errorf("small-model-layers must be between 1 and 8, got %d", layerCount)
	}
	if strings.TrimSpace(profile) == "" {
		profile = "tiny-2layer"
	}
	vocab, err := parseTokenVocab(vocabRaw)
	if err != nil {
		return debugSmallModelConfig{}, err
	}
	if strings.TrimSpace(prompt) == "" {
		return debugSmallModelConfig{}, errors.New("small model prompt must not be empty")
	}
	const hidden = 8
	embedding := defaultTokenEmbedding(len(vocab), hidden)
	lmHead := defaultTokenLMHead(hidden, len(vocab))
	layers := make([]debugSmallModelLayerConfig, layerCount)
	for i := 0; i < layerCount; i++ {
		layerScale := 1 + float64(i)/8.0
		wq := defaultAttentionProjectionWeights(hidden, 0.25/layerScale, 0.03125/layerScale)
		wk := defaultAttentionProjectionWeights(hidden, 0.1875/layerScale, -0.015625/layerScale)
		wv := defaultAttentionProjectionWeights(hidden, 0.5/layerScale, 0.0625/layerScale)
		mlpW1, mlpW2 := defaultTransformerMLPWeights(hidden, hidden*2)
		layers[i] = debugSmallModelLayerConfig{
			Wq:         wq,
			Wk:         wk,
			Wv:         wv,
			MLPW1:      mlpW1,
			MLPW2:      mlpW2,
			RMS1Weight: onesFloatVector(hidden),
			RMS2Weight: onesFloatVector(hidden),
		}
	}
	return debugSmallModelConfig{
		ModelName:  profile,
		Prompt:     prompt,
		Vocab:      vocab,
		Embedding:  embedding,
		LMHead:     lmHead,
		Layers:     layers,
		RMSEpsilon: &rmsEpsilon,
	}, nil
}

func parseDebugAttentionFloatInputs(xJSON string, wqJSON string, wkJSON string, wvJSON string) ([][]float64, [][]float64, [][]float64, [][]float64, error) {
	defaultX, defaultWq, defaultWk, defaultWv := defaultDebugAttentionFloatInputs()
	floatX := defaultX
	floatWq := defaultWq
	floatWk := defaultWk
	floatWv := defaultWv
	var err error
	if strings.TrimSpace(xJSON) != "" {
		floatX, err = parseFloatWeightsJSON(xJSON)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("attention-x: %w", err)
		}
	}
	if strings.TrimSpace(wqJSON) != "" {
		floatWq, err = parseFloatWeightsJSON(wqJSON)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("attention-wq: %w", err)
		}
	}
	if strings.TrimSpace(wkJSON) != "" {
		floatWk, err = parseFloatWeightsJSON(wkJSON)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("attention-wk: %w", err)
		}
	}
	if strings.TrimSpace(wvJSON) != "" {
		floatWv, err = parseFloatWeightsJSON(wvJSON)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("attention-wv: %w", err)
		}
	}
	if err := validateDebugAttentionShapes(floatX, floatWq, floatWk, floatWv); err != nil {
		return nil, nil, nil, nil, err
	}
	return floatX, floatWq, floatWk, floatWv, nil
}

func parseDebugTransformerFloatInputs(xJSON string, wqJSON string, wkJSON string, wvJSON string, mlpW1JSON string, mlpW2JSON string, rms1JSON string, rms2JSON string) ([][]float64, [][]float64, [][]float64, [][]float64, [][]float64, [][]float64, []float64, []float64, error) {
	defaultX, defaultWq, defaultWk, defaultWv, defaultMLPW1, defaultMLPW2, defaultRMS1, defaultRMS2 := defaultDebugTransformerFloatInputs()
	floatX := defaultX
	floatWq := defaultWq
	floatWk := defaultWk
	floatWv := defaultWv
	floatMLPW1 := defaultMLPW1
	floatMLPW2 := defaultMLPW2
	rms1Weight := defaultRMS1
	rms2Weight := defaultRMS2
	var err error
	if strings.TrimSpace(xJSON) != "" {
		floatX, err = parseFloatWeightsJSON(xJSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-x: %w", err)
		}
	}
	if strings.TrimSpace(wqJSON) != "" {
		floatWq, err = parseFloatWeightsJSON(wqJSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-wq: %w", err)
		}
	}
	if strings.TrimSpace(wkJSON) != "" {
		floatWk, err = parseFloatWeightsJSON(wkJSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-wk: %w", err)
		}
	}
	if strings.TrimSpace(wvJSON) != "" {
		floatWv, err = parseFloatWeightsJSON(wvJSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-wv: %w", err)
		}
	}
	if strings.TrimSpace(mlpW1JSON) != "" {
		floatMLPW1, err = parseFloatWeightsJSON(mlpW1JSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-mlp-w1: %w", err)
		}
	}
	if strings.TrimSpace(mlpW2JSON) != "" {
		floatMLPW2, err = parseFloatWeightsJSON(mlpW2JSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-mlp-w2: %w", err)
		}
	}
	if strings.TrimSpace(rms1JSON) != "" {
		rms1Weight, err = parseFloatVectorInput(rms1JSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-rms1-weight: %w", err)
		}
	}
	if strings.TrimSpace(rms2JSON) != "" {
		rms2Weight, err = parseFloatVectorInput(rms2JSON)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("transformer-rms2-weight: %w", err)
		}
	}
	if err := validateDebugTransformerShapes(floatX, floatWq, floatWk, floatWv, floatMLPW1, floatMLPW2, rms1Weight, rms2Weight); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	return floatX, floatWq, floatWk, floatWv, floatMLPW1, floatMLPW2, rms1Weight, rms2Weight, nil
}

func defaultDebugAttentionFloatInputs() ([][]float64, [][]float64, [][]float64, [][]float64) {
	const (
		seqLen = 4
		hidden = 16
	)
	x := make([][]float64, seqLen)
	for row := 0; row < seqLen; row++ {
		x[row] = make([]float64, hidden)
		for col := 0; col < hidden; col++ {
			sign := 1.0
			if (row+col)%3 == 0 {
				sign = -1.0
			}
			x[row][col] = sign * float64((row+1)*((col%4)+1)) / 64.0
		}
	}
	wq := defaultAttentionProjectionWeights(hidden, 0.25, 0.03125)
	wk := defaultAttentionProjectionWeights(hidden, 0.1875, -0.015625)
	wv := defaultAttentionProjectionWeights(hidden, 0.5, 0.0625)
	return x, wq, wk, wv
}

func defaultDebugTransformerFloatInputs() ([][]float64, [][]float64, [][]float64, [][]float64, [][]float64, [][]float64, []float64, []float64) {
	x, wq, wk, wv := defaultDebugAttentionFloatInputs()
	hidden := len(x[0])
	mlpHidden := hidden * 2
	mlpW1, mlpW2 := defaultTransformerMLPWeights(hidden, mlpHidden)
	rms1 := onesFloatVector(hidden)
	rms2 := onesFloatVector(hidden)
	return x, wq, wk, wv, mlpW1, mlpW2, rms1, rms2
}

func defaultTokenEmbedding(vocabSize int, hidden int) [][]float64 {
	embedding := make([][]float64, vocabSize)
	for token := 0; token < vocabSize; token++ {
		embedding[token] = make([]float64, hidden)
		for col := 0; col < hidden; col++ {
			sign := 1.0
			if (token+col)%2 == 0 {
				sign = -1.0
			}
			embedding[token][col] = sign * float64((token+1)*(col+2)) / 32.0
		}
	}
	return embedding
}

func defaultTokenLMHead(hidden int, vocabSize int) [][]float64 {
	lmHead := make([][]float64, hidden)
	for row := 0; row < hidden; row++ {
		lmHead[row] = make([]float64, vocabSize)
		for col := 0; col < vocabSize; col++ {
			sign := 1.0
			if (row+col)%3 == 0 {
				sign = -1.0
			}
			lmHead[row][col] = sign * float64((row+1)*((col%4)+1)) / 16.0
		}
	}
	return lmHead
}

func onesFloatVector(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = 1
	}
	return out
}

func defaultAttentionProjectionWeights(hidden int, diag float64, offDiag float64) [][]float64 {
	weights := make([][]float64, hidden)
	for row := 0; row < hidden; row++ {
		weights[row] = make([]float64, hidden)
		weights[row][row] = diag
		weights[row][(row+1)%hidden] = offDiag
	}
	return weights
}

func defaultTransformerMLPWeights(hidden, mlpHidden int) ([][]float64, [][]float64) {
	w1 := make([][]float64, hidden)
	for row := 0; row < hidden; row++ {
		w1[row] = make([]float64, mlpHidden)
		w1[row][row] = 0.25
		w1[row][hidden+row] = -0.125
		w1[row][(row+1)%hidden] = 0.03125
	}
	w2 := make([][]float64, mlpHidden)
	for row := 0; row < mlpHidden; row++ {
		w2[row] = make([]float64, hidden)
		col := row % hidden
		if row < hidden {
			w2[row][col] = 0.375
		} else {
			w2[row][col] = -0.25
		}
	}
	return w1, w2
}

func validateDebugAttentionShapes(x, wq, wk, wv [][]float64) error {
	if len(x) == 0 || len(x[0]) == 0 {
		return errors.New("attention-x must not be empty")
	}
	hidden := len(x[0])
	for row := range x {
		if len(x[row]) != hidden {
			return fmt.Errorf("attention-x row %d has length %d, want %d", row, len(x[row]), hidden)
		}
	}
	if err := validateAttentionProjectionShape("attention-wq", wq, hidden); err != nil {
		return err
	}
	if err := validateAttentionProjectionShape("attention-wk", wk, hidden); err != nil {
		return err
	}
	if err := validateAttentionProjectionShape("attention-wv", wv, hidden); err != nil {
		return err
	}
	if len(wq[0]) != len(wk[0]) {
		return fmt.Errorf("attention-wq output columns %d do not match attention-wk output columns %d", len(wq[0]), len(wk[0]))
	}
	return nil
}

func validateDebugTransformerShapes(x, wq, wk, wv, mlpW1, mlpW2 [][]float64, rms1Weight, rms2Weight []float64) error {
	if err := validateDebugAttentionShapes(x, wq, wk, wv); err != nil {
		return err
	}
	hidden := len(x[0])
	if len(wv[0]) != hidden {
		return fmt.Errorf("transformer-wv output columns %d must match hidden width %d for residual add", len(wv[0]), hidden)
	}
	if err := validateAttentionProjectionShape("transformer-mlp-w1", mlpW1, hidden); err != nil {
		return err
	}
	mlpHidden := len(mlpW1[0])
	if err := validateAttentionProjectionShape("transformer-mlp-w2", mlpW2, mlpHidden); err != nil {
		return err
	}
	if len(mlpW2[0]) != hidden {
		return fmt.Errorf("transformer-mlp-w2 output columns %d must match hidden width %d for residual add", len(mlpW2[0]), hidden)
	}
	if len(rms1Weight) != hidden {
		return fmt.Errorf("transformer-rms1-weight length %d does not match hidden width %d", len(rms1Weight), hidden)
	}
	if len(rms2Weight) != hidden {
		return fmt.Errorf("transformer-rms2-weight length %d does not match hidden width %d", len(rms2Weight), hidden)
	}
	for i, value := range rms1Weight {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("transformer-rms1-weight[%d] is not finite: %v", i, value)
		}
	}
	for i, value := range rms2Weight {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("transformer-rms2-weight[%d] is not finite: %v", i, value)
		}
	}
	return nil
}

func validateDebugTokenGenerationShapes(embedding, wq, wk, wv, mlpW1, mlpW2, lmHead [][]float64, rms1Weight, rms2Weight []float64, vocabSize int) error {
	if err := validateFloatMatrix("token-embedding", embedding); err != nil {
		return err
	}
	hidden := len(embedding[0])
	if len(embedding) != vocabSize {
		return fmt.Errorf("token-embedding rows %d do not match vocab size %d", len(embedding), vocabSize)
	}
	if err := validateDebugTransformerShapes([][]float64{embedding[0]}, wq, wk, wv, mlpW1, mlpW2, rms1Weight, rms2Weight); err != nil {
		return err
	}
	if err := validateAttentionProjectionShape("token-lm-head", lmHead, hidden); err != nil {
		return err
	}
	if len(lmHead[0]) != vocabSize {
		return fmt.Errorf("token-lm-head output columns %d do not match vocab size %d", len(lmHead[0]), vocabSize)
	}
	return nil
}

func validateDebugSmallModelConfig(cfg debugSmallModelConfig) error {
	if cfg.ModelName == "" {
		return errors.New("small model name must not be empty")
	}
	if err := validateTokenVocabSlice(cfg.Vocab); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.Prompt) == "" {
		return errors.New("small model prompt must not be empty")
	}
	if err := validateFloatMatrix("small-model embedding", cfg.Embedding); err != nil {
		return err
	}
	if len(cfg.Embedding) != len(cfg.Vocab) {
		return fmt.Errorf("small-model embedding rows %d do not match vocab size %d", len(cfg.Embedding), len(cfg.Vocab))
	}
	hidden := len(cfg.Embedding[0])
	if err := validateAttentionProjectionShape("small-model lm_head", cfg.LMHead, hidden); err != nil {
		return err
	}
	if len(cfg.LMHead[0]) != len(cfg.Vocab) {
		return fmt.Errorf("small-model lm_head output columns %d do not match vocab size %d", len(cfg.LMHead[0]), len(cfg.Vocab))
	}
	if len(cfg.Layers) == 0 {
		return errors.New("small-model layers must not be empty")
	}
	for i, layer := range cfg.Layers {
		if err := validateDebugTransformerShapes([][]float64{cfg.Embedding[0]}, layer.Wq, layer.Wk, layer.Wv, layer.MLPW1, layer.MLPW2, layer.RMS1Weight, layer.RMS2Weight); err != nil {
			return fmt.Errorf("small-model layer %d: %w", i, err)
		}
	}
	if cfg.RMSEpsilon == nil {
		return errors.New("small-model rms_epsilon must be set")
	}
	if *cfg.RMSEpsilon < 0 || math.IsNaN(*cfg.RMSEpsilon) || math.IsInf(*cfg.RMSEpsilon, 0) {
		return fmt.Errorf("small-model rms_epsilon must be finite and non-negative, got %v", *cfg.RMSEpsilon)
	}
	return nil
}

func validateTokenVocabSlice(vocab []string) error {
	if len(vocab) == 0 {
		return errors.New("token vocabulary must not be empty")
	}
	seen := make(map[string]struct{}, len(vocab))
	for i, token := range vocab {
		if token == "" {
			return fmt.Errorf("token vocabulary entry %d is empty", i)
		}
		if _, ok := seen[token]; ok {
			return fmt.Errorf("token vocabulary contains duplicate token %q", token)
		}
		seen[token] = struct{}{}
	}
	return nil
}

func validateFloatMatrix(name string, matrix [][]float64) error {
	if len(matrix) == 0 {
		return fmt.Errorf("%s must not be empty", name)
	}
	width := len(matrix[0])
	if width == 0 {
		return fmt.Errorf("%s must have at least one column", name)
	}
	for row := range matrix {
		if len(matrix[row]) != width {
			return fmt.Errorf("%s row %d has length %d, want %d", name, row, len(matrix[row]), width)
		}
		for col, value := range matrix[row] {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return fmt.Errorf("%s[%d][%d] is not finite: %v", name, row, col, value)
			}
		}
	}
	return nil
}

func validateAttentionProjectionShape(name string, weights [][]float64, hidden int) error {
	if len(weights) != hidden {
		return fmt.Errorf("%s rows %d do not match hidden width %d", name, len(weights), hidden)
	}
	if len(weights) == 0 || len(weights[0]) == 0 {
		return fmt.Errorf("%s must not be empty", name)
	}
	out := len(weights[0])
	for row := range weights {
		if len(weights[row]) != out {
			return fmt.Errorf("%s row %d has length %d, want %d", name, row, len(weights[row]), out)
		}
		for col, value := range weights[row] {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return fmt.Errorf("%s[%d][%d] is not finite: %v", name, row, col, value)
			}
		}
	}
	return nil
}

func parseTokenVocab(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	var vocab []string
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &vocab); err != nil {
			return nil, fmt.Errorf("invalid token vocabulary JSON: %w", err)
		}
	} else {
		for _, part := range strings.Split(raw, ",") {
			vocab = append(vocab, strings.TrimSpace(part))
		}
	}
	if len(vocab) == 0 {
		return nil, errors.New("token vocabulary must not be empty")
	}
	seen := make(map[string]struct{}, len(vocab))
	for i, token := range vocab {
		if token == "" {
			return nil, fmt.Errorf("token vocabulary entry %d is empty", i)
		}
		if _, ok := seen[token]; ok {
			return nil, fmt.Errorf("token vocabulary contains duplicate token %q", token)
		}
		seen[token] = struct{}{}
	}
	return vocab, nil
}

func tokenizePrompt(prompt string, vocab []string) ([]int, error) {
	lookup := make(map[string]int, len(vocab))
	for i, token := range vocab {
		lookup[token] = i
	}
	parts := strings.Fields(prompt)
	if len(parts) == 0 {
		return nil, errors.New("token prompt must contain at least one token")
	}
	out := make([]int, len(parts))
	for i, part := range parts {
		tokenID, ok := lookup[part]
		if !ok {
			return nil, fmt.Errorf("prompt token %q is not in vocabulary", part)
		}
		out[i] = tokenID
	}
	return out, nil
}

func tokenSequenceEmbeddings(tokenIDs []int, embedding [][]uint64) ([][]uint64, error) {
	if len(tokenIDs) == 0 {
		return nil, errors.New("token sequence must not be empty")
	}
	out := make([][]uint64, len(tokenIDs))
	for i, tokenID := range tokenIDs {
		if tokenID < 0 || tokenID >= len(embedding) {
			return nil, fmt.Errorf("token id %d at position %d is outside vocabulary size %d", tokenID, i, len(embedding))
		}
		out[i] = append([]uint64(nil), embedding[tokenID]...)
	}
	return out, nil
}

func tokenName(vocab []string, tokenID int) string {
	if tokenID < 0 || tokenID >= len(vocab) {
		return fmt.Sprintf("<invalid:%d>", tokenID)
	}
	return vocab[tokenID]
}

func tokenNames(vocab []string, tokenIDs []int) []string {
	out := make([]string, len(tokenIDs))
	for i, tokenID := range tokenIDs {
		out[i] = tokenName(vocab, tokenID)
	}
	return out
}

func encodeFixedMatrix(values [][]float64, scaleBits uint) ([][]uint64, error) {
	out := make([][]uint64, len(values))
	for row := range values {
		encoded, err := twopc.EncodeFixedVector(values[row], scaleBits)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", row, err)
		}
		out[row] = encoded
	}
	return out, nil
}

func parseFloatCSV(raw string) ([]float64, error) {
	parts := strings.Split(raw, ",")
	out := make([]float64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("invalid float vector %q", raw)
		}
		value, ok := new(big.Float).SetString(part)
		if !ok {
			return nil, fmt.Errorf("invalid float value %q", part)
		}
		f64, _ := value.Float64()
		out = append(out, f64)
	}
	if len(out) == 0 {
		return nil, errors.New("vector must not be empty")
	}
	return out, nil
}

func parseFloatVectorInput(raw string) ([]float64, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "[") {
		var out []float64
		if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
			return nil, fmt.Errorf("invalid float vector JSON: %w", err)
		}
		if len(out) == 0 {
			return nil, errors.New("vector must not be empty")
		}
		for i, value := range out {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("vector[%d] is not finite: %v", i, value)
			}
		}
		return out, nil
	}
	return parseFloatCSV(raw)
}

func parseFloatWeightsJSON(raw string) ([][]float64, error) {
	var weights [][]float64
	if err := json.Unmarshal([]byte(raw), &weights); err != nil {
		return nil, fmt.Errorf("invalid float weights JSON: %w", err)
	}
	if len(weights) == 0 {
		return nil, errors.New("weights must not be empty")
	}
	outLen := len(weights[0])
	if outLen == 0 {
		return nil, errors.New("weights must have at least one output column")
	}
	for row := range weights {
		if len(weights[row]) != outLen {
			return nil, fmt.Errorf("weight row %d has length %d, want %d", row, len(weights[row]), outLen)
		}
	}
	return weights, nil
}

func debugTruncateOutputShares(a, b []uint64, shiftBits uint) ([]twopc.Share, error) {
	if len(a) != len(b) {
		return nil, fmt.Errorf("output vector share lengths differ: %d vs %d", len(a), len(b))
	}
	shareA := make([]twopc.Share, len(a))
	shareB := make([]twopc.Share, len(b))
	for i := range a {
		shareA[i] = twopc.Share(a[i])
		shareB[i] = twopc.Share(b[i])
	}
	return twopc.DebugTruncateVector(shareA, shareB, shiftBits)
}

func sharesToUint64s(values []twopc.Share) []uint64 {
	out := make([]uint64, len(values))
	for i, value := range values {
		out[i] = uint64(value)
	}
	return out
}

func publicMatMulFloatPlain(vector []float64, weights [][]float64) ([]float64, error) {
	if len(vector) != len(weights) {
		return nil, fmt.Errorf("vector length %d does not match weight rows %d", len(vector), len(weights))
	}
	if len(weights) == 0 {
		return []float64{}, nil
	}
	outLen := len(weights[0])
	out := make([]float64, outLen)
	for i, value := range vector {
		if len(weights[i]) != outLen {
			return nil, fmt.Errorf("weight row %d has length %d, want %d", i, len(weights[i]), outLen)
		}
		for j, weight := range weights[i] {
			out[j] += value * weight
		}
	}
	return out, nil
}

func maxAbsError(a, b []float64) float64 {
	if len(a) != len(b) {
		return math.Inf(1)
	}
	var max float64
	for i := range a {
		err := math.Abs(a[i] - b[i])
		if err > max {
			max = err
		}
	}
	return max
}

func estimateSmallModelLayerOnlineBytes(stats debugAttentionRunStats, seqLen int, headDim int, valueDim int) int {
	openedMasks := stats.OpenedScoreMasks + stats.OpenedValueMasks
	publicLinearOutputs := seqLen * (headDim + headDim + valueDim + headDim*2 + valueDim)
	return (openedMasks + publicLinearOutputs) * 2 * 8
}

func sameUint64Slice(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func queryManifests(ctx context.Context, routerURL string, queryTags tags.Tags, limit int) ([]api.ComputeManifest, error) {
	query := &rtrpb.ComputeManifestRequest{}
	query.SetLimit(int32(limit))
	query.SetTags(queryTags.Slice())

	data, err := proto.Marshal(query)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal compute manifest query: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(routerURL, "/")+"/compute-manifests", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to create compute manifest request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to query router compute manifests: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("router returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	manifestList := &rtrpb.ComputeManifestList{}
	if err := proton.NewDecoder(resp.Body).Decode(manifestList); err != nil {
		return nil, fmt.Errorf("failed to decode compute manifest list: %w", err)
	}

	out := make([]api.ComputeManifest, 0, len(manifestList.GetItems()))
	for _, item := range manifestList.GetItems() {
		var manifest api.ComputeManifest
		if err := manifest.UnmarshalProto(item); err != nil {
			return nil, fmt.Errorf("failed to unmarshal compute manifest: %w", err)
		}
		out = append(out, manifest)
	}
	return out, nil
}

func attestManifest(ctx context.Context, attestationURL string, publicKey ed25519.PublicKey, manifest api.ComputeManifest) (*remote.Result, error) {
	body, err := manifest.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("failed to marshal compute manifest: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(attestationURL, "/")+"/v1/attest", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create remote attestation request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to call remote attestation service: %w", err)
	}
	defer resp.Body.Close()

	resultBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read remote attestation response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("remote attestation returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(resultBytes)))
	}

	result := &remote.Result{}
	if err := result.UnmarshalBinary(resultBytes); err != nil {
		return nil, fmt.Errorf("failed to decode remote attestation result: %w", err)
	}
	if result.NodeID != manifest.ID.String() {
		return nil, fmt.Errorf("attestation result node id mismatch: expected %s, got %s", manifest.ID, result.NodeID)
	}
	if err := result.VerifyForManifest(publicKey, manifest); err != nil {
		manifestHash := sha256.Sum256(body)
		if errors.Is(err, remote.ErrManifestHashMismatch) {
			if fallbackErr := verifyResultForManifestFields(publicKey, result, manifest); fallbackErr == nil {
				return result, nil
			}
		}
		return nil, fmt.Errorf("failed to verify signed attestation result: %w; local_manifest_hash=%x remote_manifest_hash=%x result_tags=%s",
			err,
			manifestHash,
			result.ManifestHash,
			strings.Join(result.Tags, ","))
	}

	return result, nil
}

func verifyResultForManifestFields(publicKey ed25519.PublicKey, result *remote.Result, manifest api.ComputeManifest) error {
	if err := result.Verify(publicKey); err != nil {
		return err
	}
	if result.NodeID != manifest.ID.String() {
		return fmt.Errorf("node id mismatch: expected %s, got %s", manifest.ID, result.NodeID)
	}
	expectedTags := manifest.WireTags().Slice()
	if !sameStringSet(result.Tags, expectedTags) {
		return fmt.Errorf("tags mismatch: expected %s, got %s", strings.Join(expectedTags, ","), strings.Join(result.Tags, ","))
	}
	return nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, item := range a {
		seen[item]++
	}
	for _, item := range b {
		seen[item]--
		if seen[item] < 0 {
			return false
		}
	}
	return true
}

func decodeEd25519PublicKey(hexKey string) (ed25519.PublicKey, error) {
	b, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("invalid attestation public key hex: %w", err)
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid attestation public key length: got %d, want %d", len(b), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

func mod(v, m int64) int64 {
	out := v % m
	if out < 0 {
		out += m
	}
	return out
}

func envDefault(name, fallback string) string {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	return value
}

func envInt64Default(name string, fallback int64) int64 {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	var out int64
	if _, err := fmt.Sscan(value, &out); err != nil {
		return fallback
	}
	return out
}

func envFloat64Default(name string, fallback float64) float64 {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	var out float64
	if _, err := fmt.Sscan(value, &out); err != nil {
		return fallback
	}
	return out
}

func envEnabled(name string) bool {
	v := strings.ToLower(os.Getenv(name))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
