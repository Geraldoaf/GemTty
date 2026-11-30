#version 330

// Chuva digital sutil estilo Matrix desenhada apenas nos pixels de fundo escuro.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;

out vec4 finalColor;

float hash11(float p) {
    p = fract(p * 0.1031);
    p *= p + 33.33;
    p *= p + p;
    return fract(p);
}

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);

    vec3 defaultBG = vec3(18.0, 20.0, 26.0) / 255.0;
    float bgMask = 1.0 - smoothstep(0.03, 0.14, length(base.rgb - defaultBG));

    // Grade de células para colunas da chuva
    float cellW = 14.0;
    float cellH = 18.0;
    float colIdx = floor(px.x / cellW);
    float rowIdx = floor(px.y / cellH);
    vec2 cellUV = fract(vec2(px.x / cellW, px.y / cellH));

    float seed = hash11(colIdx + 17.3);
    float speed = 2.8 + seed * 5.2;
    float streamLen = 10.0 + floor(hash11(colIdx + 91.1) * 14.0);
    float head = mod(u_time * speed + seed * 60.0, 48.0);

    float dist = head - mod(rowIdx, 48.0);
    if (dist < 0.0) {
        dist += 48.0;
    }

    float trail = clamp(1.0 - dist / streamLen, 0.0, 1.0);
    trail = pow(trail, 2.2);

    // Mini "glifo" procedural discreto dentro de cada célula
    float glyphSeed = hash11(colIdx * 31.7 + rowIdx * 13.1 + floor(u_time * 3.0) * 0.37);
    float box = step(0.25, cellUV.x) * step(cellUV.x, 0.75) * step(0.20, cellUV.y) * step(cellUV.y, 0.80);
    float glyph = box * step(0.42, glyphSeed);

    float headFlash = smoothstep(1.2, 0.0, dist);
    vec3 rainColor = vec3(0.08, 0.45, 0.22) * trail * glyph + vec3(0.28, 0.85, 0.48) * headFlash * box * 0.35;

    // Mantém intensidade baixa para não competir com o texto real do terminal
    vec3 color = base.rgb + rainColor * 0.42 * bgMask;

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
